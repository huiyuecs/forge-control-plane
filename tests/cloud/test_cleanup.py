import datetime
import importlib.util
import json
import os
from pathlib import Path
import sys
import types
import unittest
from unittest.mock import patch

class ClientError(Exception):
    def __init__(self, response): self.response=response

# AWS Lambda supplies boto3; these offline tests intentionally make no AWS calls.
boto=types.ModuleType('boto3')
errors=types.ModuleType('botocore.exceptions'); errors.ClientError=ClientError
sys.modules.setdefault('boto3',boto)
sys.modules.setdefault('botocore',types.ModuleType('botocore'))
sys.modules.setdefault('botocore.exceptions',errors)
spec=importlib.util.spec_from_file_location('cleanup',Path(__file__).resolve().parents[2]/'scripts/cloud/cleanup.py')
cleanup=importlib.util.module_from_spec(spec);spec.loader.exec_module(cleanup)

class CF:
    def __init__(self, status='CREATE_COMPLETE', owner='test'): self.status=status; self.owner=owner; self.deleted=[]
    def describe_stacks(self, StackName):
        return {'Stacks':[{'StackId':'exact-stack-id','StackStatus':self.status,'Tags':[{'Key':'DeploymentScope','Value':self.owner}]}]}
    def delete_stack(self, StackName): self.deleted.append(StackName)

class CleanupTests(unittest.TestCase):
    def env(self, hours):
        return patch.dict(os.environ,{'DELETE_AFTER':(datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(hours=hours)).isoformat(),'STACKS':json.dumps(['owned-stack']),'DEPLOYMENT_SCOPE':'test'})
    def test_no_deletion_before_deadline(self):
        with self.env(1),patch.object(cleanup.boto3,'client',create=True,side_effect=AssertionError('must not call AWS')):
            self.assertEqual(cleanup.handler({},None)['status'],'armed')
    def test_only_exact_owned_stack_id_is_deleted_after_deadline(self):
        cf=CF()
        with self.env(-1),patch.object(cleanup.boto3,'client',create=True,return_value=cf): cleanup.handler({},None)
        self.assertEqual(cf.deleted,['exact-stack-id'])
    def test_unowned_stack_is_never_deleted(self):
        cf=CF(owner='someone-else')
        with self.env(-1),patch.object(cleanup.boto3,'client',create=True,return_value=cf),self.assertRaises(RuntimeError):cleanup.handler({},None)
        self.assertEqual(cf.deleted,[])
    def test_deletion_in_progress_is_not_reissued(self):
        cf=CF(status='DELETE_IN_PROGRESS')
        with self.env(-1),patch.object(cleanup.boto3,'client',create=True,return_value=cf): self.assertEqual(cleanup.handler({},None)['status'],'deleting')
        self.assertEqual(cf.deleted,[])
    def test_access_denied_is_not_mistaken_for_missing_stack(self):
        cf=CF()
        def fail(**kwargs): raise ClientError({'Error':{'Code':'AccessDenied','Message':'denied'}})
        cf.describe_stacks=fail
        with self.env(-1),patch.object(cleanup.boto3,'client',create=True,return_value=cf),self.assertRaises(ClientError):cleanup.handler({},None)

if __name__=='__main__':unittest.main()
