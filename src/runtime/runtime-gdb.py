# GDB pretty printers for TinyGo programs. `tinygo gdb` loads this file, or run
# `source <TINYGOROOT>/src/runtime/runtime-gdb.py` by hand.

import gdb
import gdb.printing

MAX_STRING = 1024
MAX_CHILDREN = 1000
TYPE_PREFIX = "reflect/types.type:"
GO_ALIASES = {"byte": "uint8", "rune": "int32"}
# Matches MaxTypePointerDepth in compileopts/config.go.
MAX_TYPE_POINTER_DEPTH = 5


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
        try:
            typ = gdb.lookup_type("struct " + name)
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
    depth = 0
    if " + " in symbol:
        # **T is the *T type code plus 1, see getTypeCode in compiler/interface.go.
        symbol, offset = symbol.rsplit(" + ", 1)
        depth = int(offset)
    if not symbol.startswith(TYPE_PREFIX) or depth >= MAX_TYPE_POINTER_DEPTH:
        return None
    name = _decode_type_symbol(symbol) or symbol
    if depth > 0 and not name.startswith("*"):
        return None
    return "*" * depth + name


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


def _split_map_name(name):
    # Split map[K]V into K and V, allowing brackets inside K.
    if not name.startswith("map["):
        return None
    depth = 0
    for i in range(3, len(name)):
        if name[i] == "[":
            depth += 1
        elif name[i] == "]":
            depth -= 1
            if depth == 0:
                return name[4:i], name[i + 1:]
    return None


def _map_name(typ):
    while True:
        if typ.name is not None and typ.name.startswith("map["):
            return typ.name
        if typ.code != gdb.TYPE_CODE_TYPEDEF:
            return None
        typ = typ.target()


def _find_go_type(name):
    if name in ("any", "interface {}", "interface{}"):
        name = "runtime._interface"
    if name.startswith("[") and not name.startswith("[]"):
        # Array types have no DWARF name, so build them from the element type.
        n, elem = name[1:].split("]", 1)
        typ = _find_go_type(elem)
        return typ.array(int(n) - 1) if typ is not None else None
    typ = _find_type(name)
    if typ is None and name in GO_ALIASES:
        typ = _find_type(GO_ALIASES[name])
    return typ


class MapPrinter:
    # Walks the buckets of the runtime.hashmap layout in src/runtime/hashmap.go.
    def __init__(self, val, names):
        self.val = val
        self.names = names

    def _header(self):
        return self.val.cast(self.val.type.strip_typedefs()).dereference()

    def to_string(self):
        try:
            if int(self.val) == 0:
                return "nil"
            return "len=%d" % int(self._header()["count"])
        except (gdb.error, gdb.MemoryError):
            return "<unavailable>"

    def children(self):
        try:
            if int(self.val) == 0:
                return
            ktype = _find_go_type(self.names[0])
            vtype = _find_go_type(self.names[1])
            if ktype is None or vtype is None:
                return
            h = self._header()
            buckets = int(h["buckets"])
            count = int(h["count"])
            kslot = int(h["keySlotSize"])
            vslot = int(h["valueSlotSize"])
            flags = int(h["flags"])
            nbuckets = 1 << int(h["bucketBits"])
        except (gdb.error, gdb.MemoryError):
            return
        ptr = h["buckets"].type.pointer()
        header = (8 + ptr.sizeof + 7) & ~7
        bucket_size = header + 8 * kslot + 8 * vslot
        inferior = gdb.selected_inferior()
        n = 0
        for i in range(nbuckets):
            b = buckets + i * bucket_size
            while b != 0:
                try:
                    tophash = bytes(inferior.read_memory(b, 8))
                except gdb.MemoryError:
                    return
                for slot in range(8):
                    if tophash[slot] == 0:
                        continue
                    k = gdb.Value(b + header + kslot * slot)
                    v = gdb.Value(b + header + 8 * kslot + vslot * slot)
                    if flags & 1:
                        k = k.cast(ptr).dereference()
                    if flags & 2:
                        v = v.cast(ptr).dereference()
                    yield "[%d]" % n, k.cast(ktype.pointer()).dereference()
                    yield "[%d]" % n, v.cast(vtype.pointer()).dereference()
                    n += 1
                    if n >= min(count, MAX_CHILDREN):
                        return
                b = int(gdb.Value(b + 8).cast(ptr).dereference())

    def display_hint(self):
        return "map"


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
    map_name = _map_name(typ)
    if map_name is not None:
        names = _split_map_name(map_name)
        if names is not None:
            return MapPrinter(val, names)
    name = typ.strip_typedefs().name or typ.name
    if name == "string":
        return StringPrinter(val)
    if name is not None and name.startswith("[]"):
        return SlicePrinter(val)
    return None


gdb.printing.register_pretty_printer(gdb.current_objfile(), _lookup, replace=True)
