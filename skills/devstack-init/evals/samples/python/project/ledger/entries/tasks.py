from celery import shared_task

from .models import Entry


@shared_task
def reconcile(account: str) -> int:
    return Entry.objects.filter(account=account).count()
