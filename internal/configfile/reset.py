"""Read-only exact flat JSON baseline, including volume-root file closure."""
import json
import os
import stat
import sys
path,raw=sys.argv[1:3]
expected=json.loads(raw)
parent,name=os.path.split(path)
def pairs(items):
    result={}
    for key,value in items:
        if key in result:
            raise ValueError('duplicate key')
        result[key]=value
    return result
try:
    directory=os.open(parent,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        if os.listdir(directory)!=[name]:
            raise ValueError('extra volume state')
        descriptor=os.open(name,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=directory)
        with os.fdopen(descriptor,'rb') as stream:
            info=os.fstat(stream.fileno())
            if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1:
                raise ValueError('single-link regular file required')
            raw=stream.read(65537)
        if len(raw)>65536:
            raise ValueError('bounded config required')
        actual=json.loads(raw,object_pairs_hook=pairs)
        if not isinstance(actual,dict) or any(not isinstance(value,str) for value in actual.values()):
            raise ValueError('flat text configuration required')
        print(json.dumps({'verified':True,'passed':actual==expected}))
    finally:
        os.close(directory)
except (OSError,ValueError,TypeError):
    print(json.dumps({'verified':False,'passed':False}))
    sys.exit(2)
