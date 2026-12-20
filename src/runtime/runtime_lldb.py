# LLDB formatters for TinyGo programs. `tinygo lldb` loads this file, or run
# `command script import <TINYGOROOT>/src/runtime/runtime_lldb.py` by hand.

import lldb

MAX_STRING = 1024
MAX_CHILDREN = 1000
MAX_MAP_ENTRIES = 100
MAX_MAP_TEXT = 100
TYPE_PREFIX = "reflect/types.type:"
GO_ALIASES = {"byte": "uint8", "rune": "int32"}
# Matches MaxTypePointerDepth in compileopts/config.go.
MAX_TYPE_POINTER_DEPTH = 5


def _member(valobj, name):
    return valobj.GetNonSyntheticValue().GetChildMemberWithName(name)


class Unavailable(Exception):
    pass


def _unsigned(valobj):
    err = lldb.SBError()
    value = valobj.GetValueAsUnsigned(err, 0)
    if not valobj.IsValid() or err.Fail():
        raise Unavailable()
    return value


def _uint(valobj, name):
    return _unsigned(_member(valobj, name))


def string_summary(valobj, _dict):
    try:
        ptr = _uint(valobj, "ptr")
        n = _uint(valobj, "len")
        if n == 0:
            return '""'
        err = lldb.SBError()
        data = valobj.GetProcess().ReadMemory(ptr, min(n, MAX_STRING), err)
        if ptr == 0 or not err.Success():
            return "<unavailable, len=%d>" % n
        text = data.decode("utf-8", "replace").replace("\\", "\\\\").replace('"', '\\"')
        return '"%s"%s' % (text, "..." if n > MAX_STRING else "")
    except Unavailable:
        return "<unavailable>"
    except Exception as e:
        return "<error: %s>" % e


class SliceProvider:
    def __init__(self, valobj, _dict):
        self.valobj = valobj
        self.length = 0

    def update(self):
        try:
            self.ptr = _member(self.valobj, "ptr")
            self.elem = self.ptr.GetType().GetPointeeType()
            self.length = _uint(self.valobj, "len")
        except Exception:
            self.length = 0
        return False

    def num_children(self):
        return min(self.length, MAX_CHILDREN)

    def get_child_index(self, name):
        try:
            return int(name.lstrip("[").rstrip("]"))
        except ValueError:
            return -1

    def get_child_at_index(self, index):
        addr = self.ptr.GetValueAsUnsigned() + index * self.elem.GetByteSize()
        return self.valobj.CreateValueFromAddress("[%d]" % index, addr, self.elem)

    def has_children(self):
        return True


def slice_summary(valobj, _dict):
    try:
        return "len=%d cap=%d" % (_uint(valobj, "len"), _uint(valobj, "cap"))
    except Unavailable:
        return "<unavailable>"
    except Exception as e:
        return "<error: %s>" % e


def _find_type(target, name):
    # Go pointer types have no DWARF name, so build them from the element type.
    depth = 0
    while name.startswith("*"):
        name = name[1:]
        depth += 1
    typ = target.FindFirstType(name)
    if not typ.IsValid():
        return None
    for _ in range(depth):
        typ = typ.GetPointerType()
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


_type_names = {}


def _type_names_for(target):
    # Load addresses change between runs, so cache per process.
    key = (str(target.GetExecutable()), target.GetProcess().GetUniqueID())
    names = _type_names.get(key)
    if names is None:
        names = {}
        found = target.FindGlobalVariables("^type ", 100000, lldb.eMatchTypeRegex)
        for i in range(found.GetSize()):
            global_var = found.GetValueAtIndex(i)
            addr = global_var.GetLoadAddress()
            if addr != lldb.LLDB_INVALID_ADDRESS:
                names[addr] = global_var.GetName()[len("type "):]
        _type_names.clear()
        _type_names[key] = names
    return names


def _symbol_type_name(target, addr):
    symbol = target.ResolveLoadAddress(addr).GetSymbol()
    # Only type symbols, wasm data addresses can resolve to code symbols.
    if not symbol.IsValid() or not symbol.GetName().startswith(TYPE_PREFIX):
        return None
    if symbol.GetStartAddress().GetLoadAddress(target) != addr:
        return None
    return _decode_type_symbol(symbol.GetName()) or symbol.GetName()


def _type_name_for_typecode(target, typecode):
    if typecode == 0:
        return None
    names = _type_names_for(target)
    # **T is the *T type code plus 1, see getTypeCode in compiler/interface.go.
    for depth in range(MAX_TYPE_POINTER_DEPTH):
        name = names.get(typecode - depth) or _symbol_type_name(target, typecode - depth)
        if name is not None:
            if depth > 0 and not name.startswith("*"):
                return None
            return "*" * depth + name
    return None


def is_interface(sbtype, _dict):
    while sbtype.IsValid() and sbtype.IsTypedefType():
        if sbtype.GetName() == "runtime._interface":
            return True
        sbtype = sbtype.GetTypedefedType()
    return sbtype.GetName() == "runtime._interface"


def interface_summary(valobj, _dict):
    try:
        typecode = _uint(valobj, "typecode")
        if typecode == 0:
            return "nil"
        target = valobj.GetTarget()
        name = _type_name_for_typecode(target, typecode)
        if name is None:
            return "<type %#x>" % typecode
        typ = _find_type(target, name)
        value = _member(valobj, "value")
        if typ is None:
            if name.startswith("*"):
                return "(%s) %#x" % (name, _unsigned(value))
            return "(%s)" % name
        if typ.GetByteSize() <= target.GetAddressByteSize():
            # Small values are stored in the value word itself.
            dyn = valobj.CreateValueFromData("value", value.GetData(), typ)
        else:
            dyn = valobj.CreateValueFromAddress("value", _unsigned(value), typ)
        text = dyn.GetSummary() or dyn.GetValue()
        if text is None:
            text = str(dyn).split("=", 1)[-1].strip()
        return "(%s) %s" % (name, text)
    except Unavailable:
        return "<unavailable>"
    except Exception as e:
        return "<error: %s>" % e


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


def _map_name(sbtype):
    while sbtype.IsValid():
        if sbtype.GetName().startswith("map["):
            return sbtype.GetName()
        if not sbtype.IsTypedefType():
            break
        sbtype = sbtype.GetTypedefedType()
    return None


def is_map(sbtype, _dict):
    return _map_name(sbtype) is not None


def _find_go_type(target, name):
    if name in ("any", "interface {}", "interface{}"):
        name = "runtime._interface"
    if name.startswith("[") and not name.startswith("[]"):
        # Array types have no DWARF name, so build them from the element type.
        n, elem = name[1:].split("]", 1)
        typ = _find_go_type(target, elem)
        return typ.GetArrayType(int(n)) if typ is not None else None
    typ = _find_type(target, name)
    if typ is None and name in GO_ALIASES:
        typ = _find_type(target, GO_ALIASES[name])
    return typ


def _map_header(valobj):
    m = valobj.GetNonSyntheticValue()
    while m.GetType().IsTypedefType():
        m = m.Cast(m.GetType().GetTypedefedType())
    return m.Dereference()


def _map_entries(valobj, names):
    # Walks the buckets of the runtime.hashmap layout in src/runtime/hashmap.go.
    target = valobj.GetTarget()
    process = valobj.GetProcess()
    ktype = _find_go_type(target, names[0])
    vtype = _find_go_type(target, names[1])
    if ktype is None or vtype is None:
        return None
    h = _map_header(valobj)
    buckets = _uint(h, "buckets")
    count = _uint(h, "count")
    kslot = _uint(h, "keySlotSize")
    vslot = _uint(h, "valueSlotSize")
    flags = _uint(h, "flags")
    nbuckets = 1 << _uint(h, "bucketBits")
    header = (8 + target.GetAddressByteSize() + 7) & ~7
    bucket_size = header + 8 * kslot + 8 * vslot
    err = lldb.SBError()
    entries = []
    for i in range(nbuckets):
        b = buckets + i * bucket_size
        while b != 0:
            tophash = process.ReadMemory(b, 8, err)
            if not err.Success():
                return entries
            for slot in range(8):
                if tophash[slot] == 0:
                    continue
                k = b + header + kslot * slot
                v = b + header + 8 * kslot + vslot * slot
                if flags & 1:
                    k = process.ReadPointerFromMemory(k, err)
                if flags & 2:
                    v = process.ReadPointerFromMemory(v, err)
                key = valobj.CreateValueFromAddress("key", k, ktype)
                value = valobj.CreateValueFromAddress("value", v, vtype)
                entries.append((key, value))
                if len(entries) >= min(count, MAX_MAP_ENTRIES):
                    return entries
            b = process.ReadPointerFromMemory(b + 8, err)
            if not err.Success():
                return entries
    return entries


def _short(valobj):
    text = valobj.GetSummary() or valobj.GetValue()
    if text is None:
        text = str(valobj).split("=", 1)[-1]
    text = " ".join(text.split())
    if len(text) > MAX_MAP_TEXT:
        text = text[:MAX_MAP_TEXT] + "..."
    return text


def map_summary(valobj, _dict):
    # lldb does not expand children of pointer values, so the entries go in the summary.
    try:
        if _unsigned(valobj.GetNonSyntheticValue()) == 0:
            return "nil"
        count = _uint(_map_header(valobj), "count")
        names = _split_map_name(_map_name(valobj.GetType()) or "")
        entries = _map_entries(valobj, names) if names else None
        if entries is None:
            return "len=%d" % count
        text = ", ".join("%s: %s" % (_short(k), _short(v)) for k, v in entries)
        if count > len(entries):
            text += ", ..."
        return "len=%d {%s}" % (count, text)
    except Unavailable:
        return "<unavailable>"
    except Exception as e:
        return "<error: %s>" % e


def frame_args(frame, _dict):
    try:
        parts = []
        for v in frame.GetVariables(True, False, False, True):
            parts.append("%s=%s" % (v.GetName(), v.GetSummary() or v.GetValue() or "..."))
        return ", ".join(parts)
    except Exception:
        return ""


FRAME_FORMAT = (
    "frame #${frame.index}: ${ansi.fg.yellow}${frame.pc}${ansi.normal}"
    "{ ${module.file.basename}{`${function.name-without-args}"
    "(${script.frame:%s.frame_args}){${frame.no-debug}${function.pc-offset}}}}"
    "{ at ${ansi.fg.cyan}${line.file.basename}${ansi.normal}:${ansi.fg.yellow}${line.number}${ansi.normal}"
    "{:${ansi.fg.yellow}${line.column}${ansi.normal}}}"
    "{${function.is-optimized} [opt]}{${frame.is-artificial} [artificial]}\\n"
)


def __lldb_init_module(debugger, _dict):
    m = __name__
    run = debugger.HandleCommand
    run("type category define tinygo")
    run("type summary add -w tinygo -F %s.string_summary string" % m)
    run('type synthetic add -w tinygo -x "^\\[\\]" -l %s.SliceProvider' % m)
    run('type summary add -w tinygo -e -x "^\\[\\]" -F %s.slice_summary' % m)
    run("type summary add -w tinygo --recognizer-function %s.is_interface -F %s.interface_summary" % (m, m))
    run("type summary add -w tinygo -e --recognizer-function %s.is_map -F %s.map_summary" % (m, m))
    run("type category enable tinygo")
    run('settings set frame-format "%s"' % (FRAME_FORMAT % m))
