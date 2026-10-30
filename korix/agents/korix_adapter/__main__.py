"""stdio MCP entrypoint. Inherited controller descriptors are provided only by
an authorized container supervisor; they are not sockets or credential files."""
import argparse
import json
import os
import stat
import socket
import sys
from .channel import Channel
from .mcp import MCPServer

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--read-fd', type=int)
    parser.add_argument('--write-fd', type=int)
    parser.add_argument('--socket')
    parser.add_argument('--catalog', required=True)
    parser.add_argument('--gemini-wait-argument',action='store_true')
    args=parser.parse_args()
    if args.socket:
        if args.read_fd is not None or args.write_fd is not None:
            raise ValueError('choose one controller transport')
        info=os.lstat(args.socket)
        if not stat.S_ISSOCK(info.st_mode) or info.st_uid!=os.getuid() or info.st_mode & 0o077:
            raise ValueError('private owned controller socket required')
        connection=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM)
        connection.settimeout(30)
        connection.connect(args.socket)
        reader=connection.makefile('r',encoding='utf-8');writer=connection.makefile('w',encoding='utf-8')
        args.read_fd=reader.fileno();args.write_fd=writer.fileno()
    elif args.read_fd is None or args.write_fd is None:
        raise ValueError('controller transport required')
    if not args.socket and (args.read_fd < 3 or args.write_fd < 3 or args.read_fd == args.write_fd):
        raise ValueError('separate inherited controller pipes required')
    for fd in (() if args.socket else (args.read_fd,args.write_fd)):
        if not stat.S_ISFIFO(os.fstat(fd).st_mode):
            raise ValueError('controller descriptors must be pipes')
    with open(args.catalog,encoding='utf-8') as f:
        raw=f.read(262145)
    if len(raw.encode())>262144:
        raise ValueError('tool catalog too large')
    tools=json.loads(raw)
    if not isinstance(tools,list) or len(tools)>64:
        raise ValueError('bounded controller tool catalog required')
    if args.socket:
        try:
            MCPServer(Channel(reader,writer),tools,gemini_wait_argument=args.gemini_wait_argument).serve(sys.stdin,sys.stdout)
        finally:
            reader.close();writer.close();connection.close()
    else:
        with os.fdopen(args.read_fd,'r',encoding='utf-8') as reader, os.fdopen(args.write_fd,'w',encoding='utf-8') as writer:
            MCPServer(Channel(reader,writer),tools,gemini_wait_argument=args.gemini_wait_argument).serve(sys.stdin,sys.stdout)

if __name__=='__main__':
    try:main()
    except (ValueError,RuntimeError,OSError):
        print('Korix MCP adapter stopped: invalid or unavailable controller channel.',file=sys.stderr)
        raise SystemExit(3)
