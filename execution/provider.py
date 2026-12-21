"""Responses API transport. Qualification uses injected replies, never an account."""
import json
import os
import urllib.request

from campaigns.archive import canonical


class ProviderError(RuntimeError):
    pass


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args):
        return None


def post(payload,timeout):
    request=urllib.request.Request('https://api.openai.com/v1/responses', data=canonical(payload),
                  headers={'Content-Type':'application/json',
                           'Authorization':'Bearer '+os.environ['OPENAI_API_KEY']})
    try:
        with urllib.request.build_opener(NoRedirect()).open(
                request,timeout=timeout) as response:
            return json.load(response)
    except (OSError,ValueError) as exc:
        raise ProviderError('unconfirmed provider request') from exc


def normalize(response,tariff):
    usage=response.get('usage') or {}
    details=usage.get('input_tokens_details') or {}
    output=usage.get('output_tokens_details') or {}
    fields=dict(input=usage.get('input_tokens'),cached=details.get('cached_tokens'),
                writes=details.get('cache_write_tokens'),output=usage.get('output_tokens'),
                reasoning=output.get('reasoning_tokens'))
    return dict(request=response['id'],parent=None,scope='exclusive',tariff=tariff,
                absence={k:'unavailable' for k,v in fields.items() if v is None},**fields)


class Responses:
    def __init__(self,model,effort,tariff,transport=post):
        self.model=model
        self.effort=effort
        self.tariff=tariff
        self.transport=transport
        self.requests=[]
        self.log=[]

    def next(self,messages,budget,timeout):
        payload=dict(model=self.model,reasoning={'effort':self.effort},
                     input=messages,max_output_tokens=budget,store=False,
                     text={'format':{'type':'json_object'}})
        response=self.transport(payload,timeout)
        if not response.get('id'):
            raise ProviderError('missing provider identity')
        usage=normalize(response,self.tariff)
        self.requests.append(usage)
        # Explicit allowlist. Never retain reasoning items or private model state.
        self.log.append({k:response.get(k) for k in ('id','model','status','usage','created_at')})
        if response.get('model')!=self.model:
            raise ProviderError('unexpected model revision')
        return ''.join(part['text'] for item in response.get('output',[])
                       if item.get('type')=='message' for part in item.get('content',[])
                       if part.get('type')=='output_text')
