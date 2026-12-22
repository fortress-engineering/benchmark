import tempfile
import unittest
from campaigns.archive import Archive
from edition2.native import native, qualify


class NeutralBuild(unittest.TestCase):
    def test_hidden_package_and_fault(self):
        with tempfile.TemporaryDirectory() as tmp:
            db = Archive(tmp)

            def snapshot(files):
                return db.save(
                    dict(
                        schema="snapshot/1",
                        files={k: db.put(v.encode()) for k, v in files.items()},
                    )
                )

            files = {
                "go.mod": "module sample\ngo 1.25.0\n",
                "_code/x.go": "package x\nfunc Value() int{return 1}",
                "sub/go.mod": "module sibling\ngo 1.25.0\n",
                "sub/y.go": "package y",
                "_code/base_test.go": 'package x\nimport "testing"\nfunc TestBase(t *testing.T){}',
            }
            base = snapshot(files)
            path = "_code/new_test.go"
            files[path] = (
                'package x\nimport "testing"\nfunc TestNew(t *testing.T){if Value()!=1 {t.Fatal("value")}}'
            )
            good = snapshot(files)
            req = [("sample/_code", "TestBase")]
            added = ("sample/_code", "TestNew")
            healthy = native(db, good, req + [added])
            files["_code/x.go"] = files["_code/x.go"].replace("return 1", "return 2")
            faulty = native(db, snapshot(files), req + [added])
            self.assertTrue(healthy["result"])
            self.assertFalse(faulty["result"])
            self.assertTrue(
                qualify(
                    db,
                    base,
                    good,
                    [path],
                    req,
                    added,
                    healthy,
                    faulty,
                    healthy,
                    "boundary",
                    path,
                )["sensitive"]
            )
            with self.assertRaises(ValueError):
                qualify(
                    db,
                    base,
                    good,
                    [path],
                    req,
                    added,
                    healthy,
                    healthy,
                    healthy,
                    "boundary",
                    path,
                )

            # A package match alone is insufficient. Bind the newly authored test file.
            wrong_source = dict(
                healthy, test_sources={"sample/_code": ["_code/base_test.go"]}
            )
            for baseline, approved, record in [
                (base, [path], wrong_source),
                (base, [], healthy),
                (
                    snapshot({**files, "foreign/go.mod": "module foreign"}),
                    [path],
                    healthy,
                ),
            ]:
                with self.assertRaises(ValueError):
                    qualify(
                        db,
                        baseline,
                        good,
                        approved,
                        req,
                        added,
                        record,
                        faulty,
                        healthy,
                        "boundary",
                        path,
                    )
