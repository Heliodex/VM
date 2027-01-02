# A sampling profiler for a Blood build, as `blood profile --sample` needs a library that releases do not ship. From Prototypes/11:
#   (cd blood/cmd && blood build --symbols -o /tmp/p11s)
#   gdb -batch -x blood/perf/sample.py --args /tmp/p11s time 8 | grep "^R"
# PERIOD is the seconds between samples.
import collections, os, subprocess
import gdb
gdb.execute("set pagination off"); gdb.execute("handle SIGINT stop print nopass")
leaf=collections.Counter(); incl=collections.Counter(); lines=collections.Counter(); n=0
gdb.execute("starti", to_string=True)
pid=gdb.selected_inferior().pid
t=subprocess.Popen(["sh","-c","while sleep %s; do kill -INT %d 2>/dev/null || exit; done" % (os.environ.get("PERIOD","0.007"),pid)])
while True:
    try: gdb.execute("continue", to_string=True)
    except gdb.error: break
    inf=gdb.selected_inferior()
    if not inf.pid: break
    f=gdb.newest_frame()
    names=[]
    sal=f.find_sal()
    lines[(f.name(), sal.symtab.filename.split("/")[-1] if sal.symtab else "?", sal.line)]+=1
    i=0
    while f is not None and i<12:
        names.append(f.name() or "?"); f=f.older(); i+=1
    n+=1
    leaf[names[0]]+=1
    for x in set(names): incl[x]+=1
t.kill()
print("R samples",n)
print("R --- self"); [print(f"R {c*100/n:5.1f} {k}") for k,c in leaf.most_common(35)]
print("R --- inclusive"); [print(f"R {c*100/n:5.1f} {k}") for k,c in incl.most_common(30)]
print("R --- lines"); [print(f"R {c*100/n:5.1f} {k}") for k,c in lines.most_common(40)]
