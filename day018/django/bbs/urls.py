from django.contrib import admin
from django.urls import include, path

# URL の振り分けは、ここから順に上から試す。startproject は管理画面の admin/ を最初から入れる
urlpatterns = [
    path('admin/', admin.site.urls),
    path('', include('posts.urls')),
]
