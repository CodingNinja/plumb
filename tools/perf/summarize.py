"""Turn an xctrace export into ~25 lines: hangs, and where Plumb's main thread spent its time (inclusive)."""
import sys, os, collections, xml.etree.ElementTree as ET

out, secs, load = sys.argv[1], sys.argv[2], sys.argv[3]

def rows(path):
    try:
        return ET.parse(path).getroot().iter('row')
    except Exception:
        return iter(())

def resolver(root_rows):
    ids = {}
    def res(el):
        if el is None: return None
        r = el.get('ref')
        if r is not None: return ids.get(r)
        i = el.get('id')
        if i is not None: ids[i] = el
        for c in el: res(c)
        return el
    return res

# Hangs
hangs = []
res = resolver(None)
for row in rows(os.path.join(out, 'hangs.xml')):
    res(row)
    d = None
    for c in row:
        el = res(c)
        if el is not None and c.tag == 'duration':
            try: d = int(el.text) / 1e6
            except Exception: pass
    if d is not None: hangs.append(d)

# Time profile: main-thread samples, inclusive count per Plumb frame and per framework
res = resolver(None)
total = main = 0
plumb = collections.Counter()
for row in rows(os.path.join(out, 'profile.xml')):
    res(row)
    thread = bt = None
    for c in row:
        el = res(c)
        if el is None: continue
        if c.tag == 'thread': thread = el
        elif c.tag in ('backtrace', 'tagged-backtrace'):
            bt = el if el.tag == 'backtrace' else res(el.find('backtrace'))
    total += 1
    tname = (thread.get('fmt') or '') if thread is not None else ''
    if 'Main Thread' not in tname and 'main-thread' not in tname: continue
    main += 1
    seen = set()
    if bt is None: continue
    for f in bt.iter('frame'):
        f = res(f)
        if f is None: continue
        b = f.find('binary')
        b = res(b) if b is not None else None
        bn = (b.get('name') if b is not None else '') or ''
        name = f.get('name') or '?'
        if bn.startswith('Plumb') and name not in seen and 'main' not in name.split('(')[0].lower().split('.')[-1] and 'entry_point' not in name:
            seen.add(name); plumb[name] += 1

print(f"== Plumb perf summary ({secs} s, load {load.strip()}) ==")
if hangs:
    print(f"Hangs: {len(hangs)}  longest {max(hangs):.0f} ms  total {sum(hangs):.0f} ms")
else:
    print("Hangs: none recorded")
busy = f"{100*main/total:.0f}%" if total else "n/a"
print(f"Main-thread samples: {main} of {total} ({busy} of samples)")
print("Busiest Plumb code on the main thread (samples, inclusive):")
for name, n in plumb.most_common(18):
    print(f"  {n:6d}  {name[:110]}")
