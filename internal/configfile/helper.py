"""Fixed flat JSON helper. Only a declared root-volume file is selected."""
import json
import os
import stat
import sys
path, operation, raw, key, value = sys.argv[1:]
expected = json.loads(raw)
parent, name = os.path.split(path)
# Anchor all accesses to the admitted volume root, refusing a symlink root.
directory = os.open(parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
def pairs(items):
    result = {}
    for k,v in items:
        if k in result:
            raise ValueError('duplicate key')
        result[k] = v
    return result
def read():
    fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
    with os.fdopen(fd, 'rb') as f:
        info = os.fstat(f.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
            raise ValueError('single-link regular file required')
        data = f.read(65537)
    if len(data) > 65536:
        raise ValueError('bounded config required')
    data = json.loads(data, object_pairs_hook=pairs)
    if not isinstance(data, dict) or not set(data).issubset(expected) or any(not isinstance(v,str) for v in data.values()):
        raise ValueError('flat declared config required')
    return data
def write(filename, data):
    encoded = json.dumps(data, ensure_ascii=False).encode('utf-8')
    if len(encoded)>65536:
        raise ValueError('bounded config required')
    fd = os.open(filename, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=directory)
    with os.fdopen(fd, 'wb') as f:
        f.write(encoded);f.flush();os.fsync(f.fileno())
if operation == 'seed':
    if os.listdir(directory):
        raise ValueError('fresh empty volume required')
    write(name, expected)
    os.fsync(directory)
    data = read()
elif operation == 'read':
    data = read()
elif operation in ('set', 'remove'):
    data = read()
    if key not in expected:
        raise ValueError('key outside declaration')
    if operation == "remove":
        if key not in data:
            raise ValueError("declared key already missing")
        del data[key]
    else:
        data[key] = value
    temp = name + '.korix-write'
    write(temp, data)
    os.replace(temp,name,src_dir_fd=directory,dst_dir_fd=directory)
    os.fsync(directory)
    if read()!=data:
        raise ValueError('full config readback mismatch')
else:
    raise ValueError('operation')
os.close(directory)
print(json.dumps({'values':data},ensure_ascii=False))
