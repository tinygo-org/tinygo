# GDB pretty printers for TinyGo programs. `tinygo gdb` loads this file, or run
# `source <TINYGOROOT>/src/runtime/runtime-gdb.py` by hand.

import gdb
import gdb.printing

MAX_STRING = 1024
MAX_CHILDREN = 1000
TYPE_PREFIX = "reflect/types.type:"


class StringPrinter:
    def __init__(self, val):
        self.val = val

    def to_string(self):
        try:
            n = int(self.val["len"])
        except gdb.error:
            return "<unavailable>"
        if n == 0:
            return '""'
        try:
            data = gdb.selected_inferior().read_memory(int(self.val["ptr"]), min(n, MAX_STRING))
        except (gdb.error, gdb.MemoryError):
            return "<unavailable, len=%d>" % n
        text = bytes(data).decode("utf-8", "replace").replace("\\", "\\\\").replace('"', '\\"')
        return '"%s"%s' % (text, "..." if n > MAX_STRING else "")


class SlicePrinter:
    def __init__(self, val):
        self.val = val

    def to_string(self):
        try:
            return "len=%d cap=%d" % (int(self.val["len"]), int(self.val["cap"]))
        except gdb.error:
            return "<unavailable>"

    def children(self):
        try:
            ptr = self.val["ptr"]
            n = int(self.val["len"])
            int(ptr)
        except gdb.error:
            return
        for i in range(min(n, MAX_CHILDREN)):
            yield "[%d]" % i, (ptr + i).dereference()

    def display_hint(self):
        return "array"


def _find_type(name):
    # Go pointer types have no DWARF name, so build them from the element type.
    depth = 0
    while name.startswith("*"):
        name = name[1:]
        depth += 1
    try:
        typ = gdb.lookup_type(name)
    except gdb.error:
        return None
    for _ in range(depth):
        typ = typ.pointer()
    return typ


def _decode_type_symbol(name):
    # Turn reflect/types.type:pointer:named:errors.errorString into *errors.errorString.
    if not name.startswith(TYPE_PREFIX):
        return None
    rest = name[len(TYPE_PREFIX):]
    prefix = ""
    while True:
        if rest.startswith("pointer:"):
            prefix += "*"
            rest = rest[len("pointer:"):]
        elif rest.startswith("slice:"):
            prefix += "[]"
            rest = rest[len("slice:"):]
        elif rest.startswith("basic:") or rest.startswith("named:"):
            rest = rest.split(":", 1)[1]
            if ":" in rest or "{" in rest:
                return None
            return prefix + rest
        else:
            return None


def _type_name_for_typecode(typecode):
    # gdb has no reverse lookup for DWARF variables, so use the ELF symbol.
    # The demangler rewrites the Go names, so turn it off for the lookup.
    saved = [gdb.parameter("print demangle"), gdb.parameter("print asm-demangle")]
    try:
        gdb.execute("set print demangle off", to_string=True)
        gdb.execute("set print asm-demangle off", to_string=True)
        info = gdb.execute("info symbol %#x" % typecode, to_string=True)
    except gdb.error:
        return None
    finally:
        gdb.execute("set print demangle %s" % ("on" if saved[0] else "off"), to_string=True)
        gdb.execute("set print asm-demangle %s" % ("on" if saved[1] else "off"), to_string=True)
    if " in section " not in info:
        return None
    symbol = info.split(" in section ")[0].strip()
    if " + " in symbol:
        return None
    return _decode_type_symbol(symbol) or symbol


class InterfacePrinter:
    def __init__(self, val):
        self.val = val

    def to_string(self):
        try:
            typecode = int(self.val["typecode"])
        except gdb.error:
            return "<unavailable>"
        if typecode == 0:
            return "nil"
        name = _type_name_for_typecode(typecode)
        if name is None:
            return "<type %#x>" % typecode
        typ = _find_type(name)
        value = self.val["value"]
        if typ is None:
            if name.startswith("*"):
                return "(%s) %#x" % (name, int(value))
            return "(%s)" % name
        try:
            if typ.sizeof <= value.type.sizeof:
                # Small values are stored in the value word itself.
                raw = int(value).to_bytes(value.type.sizeof, _byteorder())
                dyn = gdb.Value(raw[: typ.sizeof], typ)
            else:
                dyn = value.cast(typ.pointer()).dereference()
            return "(%s) %s" % (name, dyn.format_string())
        except gdb.error as e:
            return "(%s) <error: %s>" % (name, e)


def _byteorder():
    endian = gdb.execute("show endian", to_string=True)
    return "big" if "big endian" in endian else "little"


def _is_interface(typ):
    while typ.code == gdb.TYPE_CODE_TYPEDEF:
        if typ.name == "runtime._interface":
            return True
        typ = typ.target()
    return typ.name == "runtime._interface"


def _lookup(val):
    typ = val.type
    if _is_interface(typ):
        return InterfacePrinter(val)
    name = typ.strip_typedefs().name or typ.name
    if name == "string":
        return StringPrinter(val)
    if name is not None and name.startswith("[]"):
        return SlicePrinter(val)
    return None


gdb.printing.register_pretty_printer(gdb.current_objfile(), _lookup, replace=True)
