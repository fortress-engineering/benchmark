"""Write each object and immutable pin to two independently backed volumes."""
import shutil
import subprocess
from campaigns.archive import Archive


class Replicated(Archive):
    def __init__(self,primary,mirror):
        super().__init__(primary)
        self.replica=Archive(mirror)
        roots=[self.root,self.replica.root]
        disks=[]
        for root in roots:
            letter=root.drive.rstrip(':')
            if len(letter)!=1 or not letter.isalpha():
                raise ValueError('require local disk')
            disk=subprocess.check_output(['pwsh','-NoProfile','-Command',
                f'(Get-Partition -DriveLetter {letter}).DiskNumber'],text=True).strip()
            if not disk.isdigit() or disk in disks or shutil.disk_usage(root).free<5*1024**3:
                raise ValueError('require two disks with free space')
            disks.append(disk)

    def install(self,path,data):
        target=self.replica.root/path.relative_to(self.root)
        self.replica.install(target,data)
        if target.read_bytes()!=data:
            raise ValueError('replication failure')
        super().install(path,data)
