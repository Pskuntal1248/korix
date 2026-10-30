import hashlib
from pathlib import Path
expected={'clients/mini_sre/driver.py':'ed5b099da7edefa10ecb9ac4470c97eacdad9c13d360bd4ecb28e66009123601','clients/mini_sre/mini.py':'4bca3751d65978e29b3204c0b8aa9a176ff19311db15c4787c4a3e5151afbda6','clients/mini_sre/backends.py':'8ef356e83bfaba897c95e93f30371bc260c82232481e7f282bb5f28eb5bf3987','clients/mini_sre/tools.py':'d90bfe8a16441597bd1040085e17f6161e69e210ff9c104ac4d14a11093fd3da','clients/harness/problem_id.py':'153ec37b21b774bcf760055150a35071640adad61e6964b8431a45802fbb2e7c','clients/harness/token_usage.py':'05da62035e8e5d4772a49bf55e5f935d7cf56228a04ac72c9e5fc5928f441d58'}
expected.update({'logger/__init__.py': 'c2d9d7e546d1cd8ff53d5ed7f9c8d9ab05e899296ab52ee640270ed6b6f5eec6', 'logger/handler.py': '861f138660d9b24c9ba9b805f1a57ac1095cab560b8a7121baa04f56b5facf13', 'clients/__init__.py': 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855', 'clients/mini_sre/__init__.py': '979f26cfbb29d4cd51262994ecaf6dda285a1018571fbe17e96b8324b2385835', 'clients/harness/__init__.py': '9c5cb6bced9b1ba89ff0c200b4e9f47918993406409dd7356f9a55ad0628e1b7', 'LICENSE.txt': 'c71e7a54574335adc1d33786d46f69350561ad2645444c4a99faea0fde56cfb2', 'clients/mini_sre/LICENSE-mini-swe-agent': 'ecd4dfd912d14284dd753eacb04bdd0f982ed7cac38a6503d2028a7f254a2a31'})
def verify(root):
 root=Path(root).resolve()
 for name,digest in expected.items():
  path=root/name
  if path.is_symlink() or not path.is_file() or any(p.is_symlink() for p in path.parents if p!=root.parent) or hashlib.sha256(path.read_bytes()).hexdigest()!=digest:raise ValueError('pinned upstream mini-sre source required')
 return root
