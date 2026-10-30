"""Prepare fixed MCP companion launch configs without running clients or models.

Only preinstalled Python/adapter modules and verified pinned Jev source are used.
Config preparation grants no vendor use, hosted account access or spending.
These entries are for an operator-owned approved launcher, not task/model input.
"""
import argparse,json,os,re,stat,tempfile
from pathlib import Path
from .control import load_bounded
from .native import catalog_names
from .jev import load as load_jev

def build(kind,python,modules,controller_socket,catalog_file,scope,source=None,services=None,thresholds=None,http_contract=None):
 if http_contract is not None and kind!='stratus-oracle':raise ValueError('HTTP contract only applies to weak oracle companion')
 if kind not in {'jev','radar-style','stratus-oracle','rollback'}:raise ValueError('known companion required')
 if not re.fullmatch('[a-z0-9][a-z0-9-]{0,62}',scope):raise ValueError('opaque run scope required')
 python=Path(python).absolute();modules=Path(modules).absolute();catalog_file=Path(catalog_file).absolute();controller_socket=Path(controller_socket).absolute()
 for path in [python,modules,catalog_file]:
  if any(p.is_symlink() for p in [path,*path.parents]):raise ValueError('fixed non-symlink prepared paths required')
 if not python.is_file() or not os.access(python,os.X_OK) or not (modules/'korix_adapter/__init__.py').is_file():raise ValueError('prepared executable and adapter module root required')
 if catalog_file.stat().st_size>65536:raise ValueError('bounded catalog required')
 tools=load_bounded(catalog_file);names=catalog_names(tools)
 # Socket path may not exist until supervisor startup. Never connect or create it.
 if controller_socket.exists():
  info=controller_socket.lstat()
  if not stat.S_ISSOCK(info.st_mode) or info.st_uid!=os.getuid() or info.st_mode&0o077:raise ValueError('private owned controller socket required')
 if any(p.is_symlink() for p in [controller_socket,*controller_socket.parents]):raise ValueError('controller symlink refused')
 args=['-m','korix_adapter.'+('jev_mcp' if kind=='jev' else 'radar_mcp'),'--socket',str(controller_socket),'--catalog',str(catalog_file),'--scope',scope]
 if kind=='rollback':
  if source is not None or thresholds is not None or services:raise ValueError('single-app rollback has no source, threshold or service selector')
  from .rollback import EnvRollback
  EnvRollback(None,tools);args[1]='korix_adapter.rollback_mcp';args=args[:-2]
 elif kind=='stratus-oracle':
  from .stratus_oracle_mcp import Endpoint
  if source is None or thresholds is None or len(services or [])>1:raise ValueError('pinned source, threshold file and at most one fixed service required')
  threshold_path=Path(thresholds).absolute()
  if any(p.is_symlink() for p in [threshold_path,*threshold_path.parents]) or not threshold_path.is_file() or threshold_path.stat().st_size>8192:raise ValueError('bounded fixed threshold file required')
  contract_path=None
  if http_contract is not None:
   contract_path=Path(http_contract).absolute()
   if any(p.is_symlink() for p in [contract_path,*contract_path.parents]) or not contract_path.is_file() or contract_path.stat().st_size>8192:raise ValueError('bounded fixed HTTP contract file required')
  Endpoint(source,None,tools,load_bounded(threshold_path),service=services[0] if services else None,http_contract=load_bounded(contract_path) if contract_path else None)
  args[1]='korix_adapter.stratus_oracle_mcp';args=args[:-2]
  args += ['--source',str(Path(source).absolute()),'--thresholds',str(threshold_path)]
  if services:args += ['--service',services[0]]
  if contract_path:args += ['--http-contract',str(contract_path)]
 elif kind=='jev':
  if thresholds is not None:raise ValueError('Jev has no threshold file')
  if source is None or len(services or [])>1:raise ValueError('Jev source and at most one fixed declared service required')
  from .jev_controller import JevController
  JevController(source,None,scope,tools,services[0] if services else None)
  load_jev(source);args += ['--source',str(Path(source).absolute())]
  if services:args += ['--service',services[0]]
 else:
  if thresholds is not None:raise ValueError('thresholds only apply to weak oracle companion')
  from .radar_port import RadarPort
  port=RadarPort(None,tools,scope,services)
  if not any(target in names for target in port.routes().values()):raise ValueError('at least one scoped Radar-style operation required')
  for service in port.services:args += ['--service',service]
 return {'type':'stdio','command':str(python),'args':args,'env':{'PYTHONPATH':str(modules),'PYTHONDONTWRITEBYTECODE':'1'}}

def write(config,destination):
 destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new private config destination required')
 raw=json.dumps({'mcpServers':config},indent=2).encode()+b'\n'
 if len(raw)>65536:raise ValueError('bounded companion config required')
 with tempfile.TemporaryDirectory(prefix='.companion-config-',dir=destination.parent) as temp:
  file=Path(temp)/'config';file.write_bytes(raw);file.chmod(0o400);os.link(file,destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--kind',choices=['jev','radar-style','stratus-oracle','rollback'],required=True)
 for name in ['python','modules','controller-socket','catalog-file','scope','destination']:p.add_argument('--'+name,required=True)
 p.add_argument('--http-contract');p.add_argument('--source');p.add_argument('--thresholds');p.add_argument('--service',action='append',default=[]);a=vars(p.parse_args());destination=a.pop('destination');a['services']=a.pop('service');kind=a['kind'];write({{'jev':'jev','radar-style':'radar_style','stratus-oracle':'stratus_oracle','rollback':'rollback'}[kind]:build(**a)},destination)
if __name__=='__main__':main()
