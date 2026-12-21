#!/usr/bin/env python3
"""Convert original KyxsCMS ThinkPHP admin views to Go html/templates.
HTML/CSS/JS/layout are kept verbatim; only Think template syntax is translated.
Usage: convert_admin_views.py <src_view_dir> <dst_dir>
"""
import os, re, sys

SRC, DST = sys.argv[1], sys.argv[2]

# variables that are loop locals get $ prefix; others are data map keys -> .name
LOOP_VARS = set()

def expr(e, cur_loop):
    e = e.strip()
    # $vo['id'] -> $vo.id ; $info.category -> .info.category (if not loop var)
    def repl_var(m):
        name = m.group(1)
        rest = m.group(2) or ''
        # ['x'] chains
        rest = re.sub(r"\['([^']+)'\]", r'.\1', rest)
        rest = re.sub(r'\["([^"]+)"\]', r'.\1', rest)
        if name in cur_loop:
            return '$' + name + rest
        if name == 'Think':
            return '.Think' + rest
        if name == 'Request':
            return '.Request' + rest
        return '.' + name + rest
    e = re.sub(r"\$([A-Za-z_][A-Za-z0-9_]*)((?:\.[A-Za-z_][A-Za-z0-9_]*|\['[^']+'\]|\[\"[^\"]+\"\])*)", repl_var, e)
    return e

def url_call(inner, cur_loop, cur_ctrl):
    # inner like: 'index',['category'=>$vo['id']]  or 'del' or '' or "upgrade/version"
    inner = inner.strip()
    m = re.match(r"""^(['"])(.*?)\1\s*(?:,(.*))?$""", inner, re.S)
    if not m:
        return '{{url}}'
    path = m.group(2)
    args = m.group(3)
    parts = []
    if args:
        args = args.strip()
        if args.startswith('[') and args.endswith(']'):
            args = args[1:-1]
        # split top-level commas
        items, depth, cur, q = [], 0, '', None
        for ch in args:
            if q:
                cur += ch
                if ch == q: q = None
            elif ch in '\'"':
                q = ch; cur += ch
            elif ch in '[(':
                depth += 1; cur += ch
            elif ch in '])':
                depth -= 1; cur += ch
            elif ch == ',' and depth == 0:
                items.append(cur); cur = ''
            else:
                cur += ch
        if cur.strip(): items.append(cur)
        for it in items:
            mm = re.match(r"""\s*(['"])(.*?)\1\s*=>\s*(.+)\s*$""", it, re.S)
            if mm:
                v = mm.group(3).strip()
                if re.match(r"^(['\"]).*\1$", v):
                    parts.append('"%s"' % mm.group(2)); parts.append(v.replace("'", '"'))
                elif re.match(r'^-?\d+$', v):
                    parts.append('"%s"' % mm.group(2)); parts.append(v)
                else:
                    parts.append('"%s"' % mm.group(2)); parts.append(expr(v, cur_loop))
    # resolve relative path against current controller
    full = path
    if path == '':
        full = cur_ctrl + '/index'
    elif '/' not in path:
        full = cur_ctrl + '/' + path
    return '{{url "%s"%s}}' % (full, (' ' + ' '.join(parts)) if parts else '')

def cond(c, cur_loop):
    c = c.strip()
    # check_document_position($vo['position'],$key)
    c = re.sub(r"check_document_position\(([^,]+),([^)]+)\)",
               lambda m: 'checkpos %s %s' % (expr(m.group(1), cur_loop), expr(m.group(2), cur_loop)), c)
    c = re.sub(r"isset\(([^)]+)\)", lambda m: expr(m.group(1), cur_loop), c)
    c = re.sub(r"empty\(([^)]+)\)", lambda m: 'not %s' % expr(m.group(1), cur_loop), c)
    c = re.sub(r"strtotime\('-3month'\)", 'three_months_ago', c)
    c = re.sub(r"strtotime\('([^']+)'\)", r'strtotime "\1"', c)
    # comparisons a==b a!=b a>b a<b a>=b a<=b (single)
    m = re.match(r'^(.+?)\s*(==|!=|>=|<=|>|<)\s*(.+)$', c)
    if m and 'checkpos' not in c:
        op = {'==':'eq','!=':'ne','>':'gt','<':'lt','>=':'ge','<=':'le'}[m.group(2)]
        lhs = expr(m.group(1), cur_loop) if '$' in m.group(1) else m.group(1).strip()
        rhs = m.group(3).strip()
        if '$' in rhs: rhs = expr(rhs, cur_loop)
        elif re.match(r"^'.*'$", rhs): rhs = '"' + rhs[1:-1] + '"'
        return '%s %s %s' % (op, lhs, rhs)
    if '$' in c:
        # bare var / function already converted
        if c.startswith('checkpos') or c.startswith('not '):
            return c
        return expr(c, cur_loop)
    return c

def convert(text, cur_ctrl):
    text = text.replace('__ADMIN__', '/public/admin').replace('__STATIC__', '/public/static')
    # remove upgrade official check scripts references handled later manually
    out = []
    # tokenize by { ... } template tags; careful with JS braces: Think tags start with {$, {:, {/ , {volist, {eq, {if, {else, {notempty, {empty, {present, {foreach, {switch, {case, {in, {elt, {php, {include
    tag_re = re.compile(r"\{(\$|:|/volist|/foreach|/eq|/notempty|/empty|/present|/if|/switch|/case|/in|/elt|/php|volist|foreach|eq|notempty|empty|present|if|else|switch|case|in|elt|php|include)([^{}]*)\}")
    loop_stack = []  # list of var names in scope
    switch_stack = []
    pos = 0
    for m in tag_re.finditer(text):
        out.append(text[pos:m.start()])
        kind, rest = m.group(1), m.group(2).strip()
        cur_loop = set(loop_stack)
        if kind == '$':
            body = '$' + rest
            # filters: {$x|filter=args} or {$x|default="y"} or |raw
            # split on | not inside quotes
            parts, cur, q = [], '', None
            for ch in body:
                if q:
                    cur += ch
                    if ch == q: q = None
                elif ch in '\'"':
                    q = ch; cur += ch
                elif ch == '|':
                    parts.append(cur); cur = ''
                else:
                    cur += ch
            parts.append(cur)
            base = parts[0].strip()
            # pagination / method calls
            if '->appends' in base or base in ('$list',) and len(parts) > 1 and parts[1].strip() == 'raw':
                out.append('{{.page_html}}')
            elif '->' in base:
                out.append('{{%s}}' % expr(base.split('->')[0], cur_loop))
            else:
                val = expr(base, cur_loop)
                for f in parts[1:]:
                    f = f.strip()
                    if f == 'raw':
                        continue
                    fm = re.match(r'([a-zA-Z_]+)(?:=(.+))?$', f, re.S)
                    if not fm:
                        continue
                    fname, farg = fm.group(1), fm.group(2)
                    if fname == 'default':
                        dv = (farg or "''").strip()
                        if dv.startswith("'") and dv.endswith("'"):
                            dv = '"' + dv[1:-1] + '"'
                        val = 'def %s %s' % (val, dv)
                    elif fname == 'time_format':
                        fmt = (farg or '"Y-m-d H:i"').strip().replace("'", '"')
                        val = 'time_format %s %s' % (val, fmt)
                    elif fname == 'number_format':
                        if farg:
                            val = 'number_format %s %s' % (val, farg.strip())
                        else:
                            val = 'number_format %s' % val
                    elif fname == 'count':
                        val = 'len %s' % val
                    elif fname == 'url':
                        val = 'urlval %s' % val
                    elif fname in ('htmlspecialchars_decode', 'strip_tags'):
                        val = '%s %s' % (fname, val)
                    else:
                        val = '%s %s' % (fname, val)
                out.append('{{%s}}' % val)
        elif kind == ':':
            body = rest
            um = re.match(r'url\((.*)\)$', body, re.S)
            if um:
                out.append(url_call(um.group(1), cur_loop, cur_ctrl))
            elif body.startswith('session('):
                out.append('{{.admin_username}}')
            elif 'number_format(' in body:
                mm = re.match(r'number_format\((.+?)(?:,(\d+))?\)$', body, re.S)
                inner = mm.group(1)
                # $vo.word/10000
                dm = re.match(r'(.+?)/(\d+)$', inner)
                if dm:
                    out.append('{{number_format (divf %s %s) %s}}' % (expr(dm.group(1), cur_loop), dm.group(2), mm.group(2) or '0'))
                else:
                    out.append('{{number_format %s %s}}' % (expr(inner, cur_loop), mm.group(2) or '0'))
            elif 'Think' in body or 'think' in body:
                out.append('{{.sys_info}}')
            elif body.startswith('config('):
                out.append('{{configval %s}}' % body[7:-1].replace("'", '"'))
            else:
                # generic function call func(args)
                fm = re.match(r'([a-zA-Z_\\]+)\((.*)\)$', body, re.S)
                if fm:
                    fname = fm.group(1).split('\\')[-1]
                    argstr = fm.group(2).strip()
                    args = []
                    if argstr:
                        for a in re.split(r',(?![^\[]*\])', argstr):
                            a = a.strip()
                            if '$' in a: args.append(expr(a, cur_loop))
                            elif a.startswith("'"): args.append('"' + a[1:-1] + '"')
                            else: args.append(a)
                    out.append('{{%s %s}}' % (fname, ' '.join(args)))
                else:
                    out.append('{{%s}}' % expr(body, cur_loop) if '$' in body else body)
        elif kind in ('volist', 'foreach'):
            nm = re.search(r'name="([^"]+)"', rest)
            idm = re.search(r'(?:id|item)="([^"]+)"', rest)
            keym = re.search(r'key="([^"]+)"', rest)
            name = nm.group(1) if nm else 'list'
            vid = idm.group(1) if idm else 'vo'
            key = keym.group(1) if keym else 'key'
            # name may be Think.config... or menu.main or $list
            if name.startswith(':'):
                mm = re.match(r':([a-zA-Z_]+)\((.+)\)$', name)
                src = '%s %s' % (mm.group(1), expr(mm.group(2), cur_loop)) if mm else '.' + name
            elif name.startswith('$'):
                src = expr(name, cur_loop)
            else:
                nm2 = re.sub(r"\['([^']+)'\]", r'.\1', name)
                first = nm2.split('.')[0]
                src = ('$' + nm2) if first in cur_loop else ('.' + nm2)
            loop_stack.append(vid); loop_stack.append(key); loop_stack.append('i')
            out.append('{{range $%s, $%s := %s}}' % (key, vid, src))
        elif kind in ('/volist', '/foreach'):
            for _ in range(3):
                if loop_stack: loop_stack.pop()
            out.append('{{end}}')
        elif kind in ('eq', 'elt', 'in'):
            nm = re.search(r'name="([^"]+)"', rest)
            vm = re.search(r'value="([^"]*)"', rest)
            name = (nm.group(1) if nm else '').split('|')[0]
            value = vm.group(1) if vm else ''
            if name.endswith('|count'):
                lhs = 'len %s' % expr('$' + name[:-6], cur_loop) if not name.startswith('$') else 'len %s' % expr(name[:-6], cur_loop)
                # name like sub_menu|count where sub_menu is loop var
                base = name[:-6]
                lhs = 'len $%s' % base if base in cur_loop else 'len .%s' % base
            elif name.startswith('$'):
                lhs = expr(name, cur_loop)
            elif '.' in name:
                # vo.status or Request.param.x or info.x
                first = name.split('.')[0]
                lhs = ('$' + name) if first in cur_loop else ('.' + name)
            else:
                lhs = ('$' + name) if name in cur_loop else ('.' + name)
            if value.startswith('$'):
                rhs = expr(value, cur_loop)
            elif re.match(r'^-?\d+$', value):
                rhs = value
            else:
                rhs = '"%s"' % value
            if name == 'i':
                lhs = '(add $key 1)'
            op = {'eq': 'eq', 'elt': 'le', 'in': 'inlist'}[kind]
            if kind == 'in':
                out.append('{{if inlist %s %s}}' % (lhs, rhs))
            else:
                out.append('{{if %s %s %s}}' % (op, lhs, rhs))
        elif kind in ('/eq', '/elt', '/in', '/notempty', '/empty', '/present', '/if'):
            out.append('{{end}}')
        elif kind in ('notempty', 'present'):
            nm = re.search(r'name="([^"]+)"', rest)
            name = nm.group(1) if nm else ''
            if name.startswith('$'):
                v = expr(name, cur_loop)
            else:
                first = name.split('.')[0]
                v = ('$' + name) if first in cur_loop else ('.' + name)
            out.append('{{if %s}}' % v)
        elif kind == 'empty':
            nm = re.search(r'name="([^"]+)"', rest)
            name = nm.group(1) if nm else ''
            first = name.split('.')[0]
            v = ('$' + name) if first in cur_loop else ('.' + name)
            out.append('{{if not %s}}' % v)
        elif kind == 'if':
            cm = re.search(r'condition="([^"]*)"', rest)
            c = cm.group(1) if cm else rest
            out.append('{{if %s}}' % cond(c, cur_loop))
        elif kind == 'else':
            # {else/} or {else if .../}
            if 'if' in rest:
                cm = re.search(r'condition="([^"]*)"', rest)
                c = cm.group(1) if cm else rest.replace('if', '', 1)
                out.append('{{else if %s}}' % cond(c, cur_loop))
            else:
                out.append('{{else}}')
        elif kind == 'switch':
            nm = re.search(r'name="([^"]+)"', rest)
            name = nm.group(1) if nm else ''
            first = name.split('.')[0]
            v = ('$' + name) if first in cur_loop else ('.' + name)
            switch_stack.append([v, True])
            out.append('')
        elif kind == 'case':
            vm = re.search(r'value="([^"]*)"', rest)
            value = vm.group(1) if vm else ''
            rhs = value if re.match(r'^-?\d+$', value) else '"%s"' % value
            if switch_stack:
                v, first = switch_stack[-1]
                out.append('{{if eq %s %s}}' % (v, rhs) if first else '{{else if eq %s %s}}' % (v, rhs))
                switch_stack[-1][1] = False
        elif kind == '/case':
            out.append('')
        elif kind == '/switch':
            if switch_stack:
                switch_stack.pop()
                out.append('{{end}}')
        elif kind == 'php':
            out.append('<!--php-->')
        elif kind == '/php':
            out.append('')
        elif kind == 'include':
            out.append('')
        pos = m.end()
    out.append(text[pos:])
    s = ''.join(out)
    s = s.replace('{{url}}', '{{.current_url}}')
    # escape layui laytpl tags {{# ... }} and {{ var }} (JS-side templates)
    def esc(m):
        inner = m.group(0)
        if '{{def ' in inner or '{{url ' in inner:
            return inner
        return '{{`' + inner + '`}}'
    s = re.sub(r'\{\{#.*?\}\}', esc, s, flags=re.S)
    s = re.sub(r'\{\{\s*(?:index|item|citem|ritem|rindex|cindex|d\[|d\.)[^}]*\}\}', esc, s)
    s = s.replace('{{def .info.category_fixed "0"}}', '{{.info.category_fixed}}')
    # bracket access leftovers .x['y'] -> .x.y
    s = re.sub(r"\['([^']+)'\]", r'.\1', s)
    return s

for root, dirs, files in os.walk(SRC):
    for fn in files:
        if not fn.endswith('.html'):
            continue
        src = os.path.join(root, fn)
        rel = os.path.relpath(src, SRC)
        ctrl = rel.split(os.sep)[0] if os.sep in rel else 'index'
        dst = os.path.join(DST, rel)
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        text = open(src, encoding='utf-8', errors='replace').read()
        open(dst, 'w', encoding='utf-8').write(convert(text, ctrl))
        print(rel)
