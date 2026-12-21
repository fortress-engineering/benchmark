import subprocess
import tempfile
import unittest
from pathlib import Path

from evaluation.intrinsic import compare, graph, inspect_snapshot, naming


class Inventory(unittest.TestCase):
    def test_rename(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name in ('code_guide.md', 'data_guide.md', 'info_guide.md', 'mod_guide.md'):
                (root/name).write_text('unchanged')
            initial = inspect_snapshot(root, None)
            for old, new in zip(sorted(root.glob('*.md')), ['code','data','info','mods']):
                old.rename(root/(new+'.md'))
            change = compare(initial, inspect_snapshot(root, None))
            lengths = change['filename_chars']
            self.assertEqual([lengths['before'], lengths['after']], [51, 28])
            self.assertAlmostEqual(lengths['reduction'], 23/51)
            self.assertEqual(change['storage_bytes']['delta'], 0)

    def test_tree_and_graph(self):
        self.assertEqual(naming(['a/x', 'a/y', 'b/z'])['mean_tree_distance'], 10/3)
        self.assertEqual(naming(['pkg/pkg_pkg.go'])['repeated_token_chars']['total'], 6)
        result = graph('abcd', ['ab', 'bc', 'cb'])
        self.assertEqual(result['cycles'], [('b','c')])
        self.assertEqual(result['nodes']['c']['affected'], ['a','b'])
        self.assertEqual(result['nodes']['d']['propagation'], 0)

    def test_parser(self):
        with tempfile.TemporaryDirectory() as tmp:
            tool = Path(tmp)/'parse.exe'
            subprocess.run(['go','build','-o', str(tool), '.'], check=True,
                           cwd=Path(__file__).resolve().parents[1]/'evaluation/go_inventory')
            root = Path(tmp)/'fixture'
            (root/'logic').mkdir(parents=True)
            (root/'go.mod').write_text('module example\n')
            (root/'main.go').write_text('package main\nimport "example/logic"\n')
            (root/'logic/rules.go').write_text("""package logic
// Public gate
func Gate(a,b bool)bool {
 if a && b { return false }
 return true
}
func Other(a,b bool)bool {
 if a && b { return false }
 return true
}
""")
            (root/'logic/rules_test.go').write_bytes((root/'logic/rules.go').read_bytes())
            data = inspect_snapshot(root, tool)
            self.assertEqual(data['imports']['edges'], [('.', 'logic')])
            self.assertEqual(data['api_doc_coverage'], .5)
            self.assertEqual(data['complexity']['total'], 6)
            self.assertEqual(data['source_clones']['surplus'], 4)
            (root/'malformed.go').write_text('syntax error')
            with self.assertRaises(subprocess.CalledProcessError):
                inspect_snapshot(root, tool)
