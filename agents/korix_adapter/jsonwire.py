"""Strict JSON framing shared by local transports. No duplicate fields."""
import json,math

def strict_json(raw):
 def pairs(items):
  result={}
  for key,value in items:
   if key in result:raise ValueError('duplicate JSON field')
   result[key]=value
  return result
 def invalid(value):raise ValueError('nonfinite JSON number')
 def number(value):
  result=float(value)
  if not math.isfinite(result):raise ValueError('nonfinite JSON number')
  return result
 return json.loads(raw,object_pairs_hook=pairs,parse_constant=invalid,parse_float=number)
