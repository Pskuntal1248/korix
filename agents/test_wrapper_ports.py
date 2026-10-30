import json,unittest
from pathlib import Path
from korix_adapter.wrapper_ports import ClaudeUsage,CursorResult
SOURCE=Path(__file__).parent/'upstream_sregym'
class WrapperPortTests(unittest.TestCase):
 def test_actual_claude_last_update_dedup_and_inclusive_cache(self):
  parser=ClaudeUsage(SOURCE)
  def event(id,usage):return {'type':'assistant','message':{'id':id,'usage':usage}}
  r=parser.usage([event('one',{'input_tokens':1,'output_tokens':2,'cache_read_input_tokens':3,'cache_creation_input_tokens':4}),event('one',{'input_tokens':2,'output_tokens':5,'cache_read_input_tokens':3,'cache_creation_input_tokens':4})])
  self.assertEqual(r['calls'],1);self.assertEqual(r['client_reported']['input_tokens'],9);self.assertEqual(r['client_reported']['total_tokens'],14);self.assertEqual(r['upstream_known_subtotals']['total_tokens'],14)
 def test_claude_partial_counts_not_zero_or_complete(self):
  r=ClaudeUsage(SOURCE).usage([{'type':'assistant','message':{'id':'one','usage':{'input_tokens':2,'output_tokens':5}}}]);self.assertIsNone(r['client_reported']['input_tokens']);self.assertIsNone(r['client_reported']['total_tokens']);self.assertEqual(r['known_subtotals']['output_tokens'],5)
 def test_cursor_actual_result_parser_unknown_usage(self):
  p=CursorResult(SOURCE);r=p.parse(json.dumps({'result':'visible answer'}));self.assertEqual(r['result'],'visible answer');self.assertIsNone(r['client_reported']['total_tokens'])
  with self.assertRaises(ValueError):p.parse('{"result":"x","result":"y"}')
 def test_invalid_tokens_or_missing_stable_identity_refuse(self):
  p=ClaudeUsage(SOURCE)
  for message in [{'usage':{'input_tokens':1}},{'id':'one','usage':{'input_tokens':True}},{'id':'one','usage':{'output_tokens':-1}}]:
   with self.assertRaises(ValueError):p.usage([{'type':'assistant','message':message}])
if __name__=='__main__':unittest.main()
