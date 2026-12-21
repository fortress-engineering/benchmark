"""Snapshot-backed editing with explicit observation of every file read."""
import difflib
import re
import time
from pathlib import PurePosixPath

from execution.sandbox import execute

COMMANDS = {'test':['go','test','-count=1','./...'], 'vet':['go','vet','./...'],
            'build':['go','build','-o','/tmp/application','.'],
            'format':['gofmt','-d','.']}
EDIT = {'write','replace','delete','move'}
ACTIONS = set(COMMANDS) | EDIT | {'list','search','read','diff'}
GUIDE = """Return one JSON object per turn, without Markdown. Use action plus applicable string fields.
list lists paths. read uses path. search uses text (literal) throughout this project.
diff shows all changes from start. list/read/search/diff allow offset in characters (integer).
write uses path and text for full UTF-8 contents. replace uses path, old and text, matching old exactly once.
move uses path and destination. delete uses path. Paths use / relative to the project.
test, vet, build, format run Go tests, vet, build or gofmt -d in a fresh offline worker.
submit records a complete candidate with answer (string), then permits self-correction without evaluator feedback.
finish records a final candidate with answer (string) and ends the run. Each submission must include the full requested answer.
No external tools or delegation. Never include private reasoning. Provide only requested answers and evidence."""


class Workspace:
    def __init__(self,store,baseline,readonly=False,commands=None):
        self.store=store
        self.initial=store.snapshot(baseline)
        self.files=dict(self.initial)
        self.readonly=readonly
        self.commands=COMMANDS if commands is None else commands
        self.source=baseline
        self.tools=[]
        self.processes=[]

    def text(self,path,initial=False):
        files=self.initial if initial else self.files
        if path not in files:
            raise ValueError('path absent')
        return self.store.read(files[path]).decode()

    def edit(self,action,path,request):
        if self.readonly:
            raise ValueError('read-only assignment')
        updated=dict(self.files)
        if action=='move':
            dest=request['destination']
            if dest in updated:
                raise ValueError('destination exists')
            updated[dest]=updated.pop(path)
        elif action=='delete':
            del updated[path]
        else:
            content=request['text']
            if action=='replace':
                old=request['old']
                original=self.text(path)
                if not old or original.count(old)!=1:
                    raise ValueError('require one exact occurrence')
                content=original.replace(old,content)
            raw=content.encode()
            if len(raw)>262144 or b'\x00' in raw:
                raise ValueError('invalid text file or size')
            updated[path]=self.store.put(raw)
        if len(updated)>1024:
            raise ValueError('file limit exceeded')
        for p in updated:
            if (not re.fullmatch(r'[a-zA-Z0-9_./+@-]{1,200}',p)
                    or any(str(parent) in updated for parent in PurePosixPath(p).parents)):
                raise ValueError('invalid path or file hierarchy')
        key=self.store.save(dict(schema='snapshot/1',files=updated))
        self.store.snapshot(key)
        self.files=updated
        self.source=key
        return 'saved'

    def perform(self,request,paths,seconds):
        action=request['action']
        path=request.get('path','')
        if action in EDIT:
            return self.edit(action,path,request)
        if action=='list':
            return '\n'.join(sorted(self.files))
        if action=='read':
            text=self.text(path)
            paths.append(path)
            return text
        if action=='search':
            matches=[]
            for name in sorted(self.files):
                lines=self.text(name).splitlines()
                for i,line in enumerate(lines,1):
                    if request['text'] in line:
                        matches.append(f'{name}:{i}:{line}')
            return '\n'.join(matches)
        if action=='diff':
            lines=[]
            for name in sorted(self.initial.keys()|self.files.keys()):
                if self.initial.get(name)==self.files.get(name):
                    continue
                old=self.text(name,True) if name in self.initial else ''
                new=self.text(name) if name in self.files else ''
                lines.extend(difflib.unified_diff(old.splitlines(),new.splitlines(),
                                                  'a/'+name,'b/'+name,lineterm=''))
            return '\n'.join(lines)
        if action in self.commands:
            result=execute(self.store,self.source,self.commands[action],seconds)
            self.processes.append(result)
            return f"exit={result['exit']} limit={result['reason']}\n"+result['stdout']+result['stderr']
        raise ValueError('unknown action')

    def call(self,request,seconds):
        paths=[]
        started=time.monotonic()
        before=self.source
        action=request.get('action','')
        if not isinstance(action,str) or action not in ACTIONS|set(self.commands):
            action='invalid'
        try:
            offset=request.get('offset',0)
            if type(offset)!=int or offset<0:
                raise ValueError('nonnegative offset required')
            if any(not isinstance(v,str) for k,v in request.items() if k!='offset'):
                raise ValueError('string values required')
            if action=='invalid':
                raise ValueError('unknown action')
            raw=self.perform(request,paths,seconds)
            result=raw[offset:offset+16000]
            if action=='search':
                paths.extend(sorted({line.split(':',1)[0] for line in result.splitlines()
                                     if line.split(':',1)[0] in self.files}))
            if offset+len(result)<len(raw):
                result+=f'\n[continued at offset {offset+len(result)}]'
        except (ValueError,KeyError,TypeError) as exc:
            result='input error: '+str(exc)
        self.tools.append(dict(action=action,paths_read=paths,bytes=len(result.encode()),
                          before=before,after=self.source,wall_ms=round(1000*(time.monotonic()-started))))
        return result
