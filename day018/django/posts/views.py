from django.shortcuts import redirect, render
from django.urls import reverse

from .forms import PostForm
from .models import Post


# 関数1つで GET（一覧）と POST（投稿）を受ける。Laravel・Rails と違い、メソッドでの振り分けを自分で書く（day17 の bbs.php に近い）
def index(request):
    if request.method == 'POST':
        form = PostForm(request.POST)
        if form.is_valid():
            post = form.save()
            # PRG。303（redirect() の既定は 302）
            response = redirect(reverse('posts:index') + f'#post-{post.id}')
            response.status_code = 303
            return response
    else:
        form = PostForm()

    posts = Post.objects.only('id', 'name', 'body', 'created_at').order_by('-id')[:20]
    # 弾かれた時もここで描き直す。状態コードは書かなければ 200
    return render(request, 'posts/index.html', {'form': form, 'posts': posts})
