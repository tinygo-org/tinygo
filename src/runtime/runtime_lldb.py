# LLDB formatters for TinyGo programs. `tinygo lldb` loads this file, or run
# `command script import <TINYGOROOT>/src/runtime/runtime_lldb.py` by hand.

import lldb

MAX_STRING = 1024
MAX_CHILDREN = 1000
TYPE_PREFIX = "reflect/types.type:"


def _member(valobj, name):
    return valobj.GetNonSyntheticValue().GetChildMemberWithName(name)


def _uint(valobj, name):
    return _member(valobj, name).GetValueAsUnsigned()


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


def _type_name_for_typecode(target, typecode):
    if not _type_names:
        found = target.FindGlobalVariables("^type ", 100000, lldb.eMatchTypeRegex)
        for i in range(found.GetSize()):
            global_var = found.GetValueAtIndex(i)
            addr = global_var.GetLoadAddress()
            if addr != lldb.LLDB_INVALID_ADDRESS:
                _type_names[addr] = global_var.GetName()[len("type "):]
        _type_names[0] = None
    name = _type_names.get(typecode)
    if name is None:
        symbol = target.ResolveLoadAddress(typecode).GetSymbol()
        if symbol.IsValid():
            name = _decode_type_symbol(symbol.GetName()) or symbol.GetName()
    return name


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
                return "(%s) %#x" % (name, value.GetValueAsUnsigned())
            return "(%s)" % name
        if typ.GetByteSize() <= target.GetAddressByteSize():
            # Small values are stored in the value word itself.
            dyn = valobj.CreateValueFromData("value", value.GetData(), typ)
        else:
            dyn = valobj.CreateValueFromAddress("value", value.GetValueAsUnsigned(), typ)
        text = dyn.GetSummary() or dyn.GetValue()
        if text is None:
            text = str(dyn).split("=", 1)[-1].strip()
        return "(%s) %s" % (name, text)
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
    run("type category enable tinygo")
    run('settings set frame-format "%s"' % (FRAME_FORMAT % m))
