from django.db import migrations, models


class Migration(migrations.Migration):
    initial = True
    dependencies = []
    operations = [
        migrations.CreateModel(
            name="Entry",
            fields=[
                ("id", models.BigAutoField(primary_key=True, serialize=False)),
                ("account", models.CharField(max_length=64)),
                ("amount_cents", models.BigIntegerField()),
                ("booked_at", models.DateTimeField(auto_now_add=True)),
            ],
        ),
    ]
