from django.db import models


# Laravel・Rails と違い、列をモデルに書く（DB から読むのではなく、ここからマイグレーションを作る）。
# テーブル名は「アプリ名_クラス名」の posts_post になる（規約）。主キー id は書かなくても付く
class Post(models.Model):
    name = models.CharField(max_length=30)
    body = models.CharField(max_length=500)
    created_at = models.DateTimeField(auto_now_add=True)   # 作った時に Django が入れる（updated_at は書かなければ作らない）
