"""Profile-specific qualification probes added only to disposable copies."""
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

PROBES = {
    'hexagonal': """
import "orders/internal/core"
type probe struct { core.Store; wrote bool }
func (p *probe) Account(id string, active bool) { p.wrote = id=="A" && active }
func (p *probe) View() core.State { return core.State{} }
func TestBoundary(t *testing.T) {
    p:=&probe{}
    app:=core.New(p)
    result,_:=app.Handle(core.Command{Op:"account",Customer:"A",Active:true})
    if !p.wrote || result!="ok" { t.Fatal("application bypassed port") }
}
""",
    'domain_driven': """
import "orders/internal/sales"
import "orders/internal/warehouse"
func TestBoundary(t *testing.T) {
    var item warehouse.Item
    if item.Receive(2)!="ok" || !item.Hold(2) || item.Hold(1) { t.Fatal("capacity") }
    order:=sales.Reserve("A","X",2,105)
    if _,code:=order.Apply("pay",false);code!="ok" { t.Fatal(code) }
    change,code:=order.Apply("cancel",false)
    if code!="ok" || change.Payment!=-210 || change.Released!=2 { t.Fatal("compensation") }
    item.Release(change.Released)
    if item.Available()!=2 { t.Fatal("stock") }
    if _,code:=order.Apply("cancel",false);code!="conflict" { t.Fatal("duplicate") }
}
""",
    'clean': """
import "orders/internal/entity"
func TestBoundary(t *testing.T) {
    s:=entity.Reserve("A","X",2,105)
    if s.Change("pay",false)!="ok" || s.Captured()!=210 { t.Fatal("pay") }
    if s.Change("cancel",false)!="ok" || s.Captured()!=0 || s.Committed()!=0 { t.Fatal("release") }
    if code,_:=session()(Command{Op:"report"}); code!="ok" { t.Fatal("capture presenter") }
}
""",
    'conventional_go': """
func TestBoundary(t *testing.T) {
    apply:=reserve(t)
    if code,s:=apply(Command{Op:"cancel",ID:"one"}); code!="ok" || s.Products["X"].Stock!=20 {
        t.Fatal("store release")
    }
    if code,s:=apply(Command{Op:"cancel",ID:"one"}); code!="conflict" || s.Products["X"].Stock!=20 {
        t.Fatal("double release")
    }
}
"""
}


class Fidelity(unittest.TestCase):
    def test_boundaries(self):
        root=Path(__file__).resolve().parents[1]/'implementations'
        for profile,probe in PROBES.items():
            with self.subTest(profile=profile), tempfile.TemporaryDirectory() as temp:
                path=shutil.copytree(root/profile,Path(temp)/'src')
                (path/'boundary_test.go').write_text('package main\nimport "testing"\n'+probe)
                subprocess.run(['go','test','-count=1','-run','^TestBoundary$','.'],cwd=path,check=True)
