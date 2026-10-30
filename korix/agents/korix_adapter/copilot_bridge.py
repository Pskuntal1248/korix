"""Pinned Copilot1.0.105 facade to controller-owned inference.

Client sampling hints are checked against the pinned shape but not forwarded.
This explicit controller-generation mode is not sampling-equivalent to Copilot's
native provider. Real accounting remains entirely in the controller broker.
"""
import copy
from .opencode_bridge import OpenCodeBridge


class CopilotBridge(OpenCodeBridge):
    def complete(self, request):
        fields = {'model','messages','temperature','top_p','frequency_penalty',
                  'presence_penalty','max_tokens','tools','stream','stream_options'}
        if not isinstance(request, dict) or set(request) != fields:
            raise ValueError('exact pinned Copilot request required')
        for name, expected in [('temperature',0),('top_p',0.95),
                               ('frequency_penalty',0),('presence_penalty',0)]:
            if type(request[name]) not in (int,float) or request[name] != expected:
                raise ValueError('unsupported client sampling hints')
        converted = copy.deepcopy(request)
        for key in ('temperature','top_p','frequency_penalty','presence_penalty'):
            del converted[key]
        converted['tool_choice'] = 'auto'
        if not isinstance(converted['tools'],list):
            raise ValueError('fixed tool inventory required')
        # Convert only exact known aliases, never arbitrary names/prefixes.
        aliases = {'korix-'+t['name']:'korix_'+t['name'] for t in self.catalog}
        for tool in converted['tools']:
            if not isinstance(tool,dict) or set(tool)!={'type','function'}:
                raise ValueError('function schema required')
            fn=tool['function']
            if not isinstance(fn,dict) or fn.get('name') not in aliases:
                raise ValueError('tool outside fixed inventory')
            fn['name']=aliases[fn['name']]
        messages=converted['messages']
        if not isinstance(messages,list):
            raise ValueError('complete message history required')
        for message in messages:
            if not isinstance(message,dict):
                raise ValueError('message object required')
            if message.get('role')=='assistant':
                if message.pop('refusal',None) is not None:
                    raise ValueError('refusal is not a complete tool call')
                calls=message.get('tool_calls')
                if not isinstance(calls,list) or len(calls)!=1:
                    raise ValueError('one complete call required')
                fn=calls[0].get('function') if isinstance(calls[0],dict) else None
                if not isinstance(fn,dict) or fn.get('name') not in aliases:
                    raise ValueError('history tool outside fixed inventory')
                fn['name']=aliases[fn['name']]
        result=super().complete(converted)
        call=result['choices'][0]['message']['tool_calls'][0]
        reverse={v:k for k,v in aliases.items()}
        call['function']['name']=reverse[call['function']['name']]
        return result
