from django import forms

from .models import Post


# 受け取る項目と検証。ModelForm はモデルの列（max_length など）から検証を作る（Laravel の validate()、Rails の validates に当たる）
class PostForm(forms.ModelForm):
    class Meta:
        model = Post
        fields = ['name', 'body']
        error_messages = {
            'body': {'required': '本文を入れてください', 'max_length': '本文は500文字以内にしてください'},
            'name': {'max_length': '名前は30文字以内にしてください'},
        }

    # name は空でもよい（モデルの列は NOT NULL のままにして、空なら名無しさんを入れる）
    name = forms.CharField(max_length=30, required=False, error_messages={'max_length': '名前は30文字以内にしてください'})

    def clean_name(self):
        return self.cleaned_data['name'] or '名無しさん'
