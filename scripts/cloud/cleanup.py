"""Cloud-resident TTL watchdog. Deletes only this deployment's tagged stacks."""
import datetime
import json
import os
import boto3
from botocore.exceptions import ClientError


def handler(event, context):
    now = datetime.datetime.now(datetime.timezone.utc)
    deadline = datetime.datetime.fromisoformat(os.environ['DELETE_AFTER'])
    remaining = (deadline - now).total_seconds()
    if remaining > 0:
        return {'status': 'armed', 'secondsUntilCleanup': int(remaining), 'deleteAfter': deadline.isoformat()}
    cf = boto3.client('cloudformation')
    for name in json.loads(os.environ['STACKS']):
        try:
            stack = cf.describe_stacks(StackName=name)['Stacks'][0]
        except ClientError as exc:
            if exc.response['Error']['Code'] == 'ValidationError' and 'does not exist' in exc.response['Error']['Message']:
                continue
            raise
        if stack['StackStatus'] == 'DELETE_COMPLETE':
            continue
        tags = {tag['Key']: tag['Value'] for tag in stack.get('Tags', [])}
        if tags.get('DeploymentScope') != os.environ['DEPLOYMENT_SCOPE']:
            raise RuntimeError('Refusing to delete a stack without the expected deployment ownership tag: '+name)
        if stack['StackStatus'] != 'DELETE_IN_PROGRESS':
            cf.delete_stack(StackName=stack['StackId'])
        result = {'status':'deleting', 'stack':name, 'observedStatus':stack['StackStatus']}
        print(json.dumps(result))
        return result
    # The guard stack is listed last. Its deletion removes this function, rule,
    # scoped execution role and log group. No local login or running Mac is needed.
    return {'status':'complete'}
