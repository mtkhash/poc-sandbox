class PostsController < ApplicationController
  # 一覧。ビューはメソッド名から app/views/posts/index.html.erb に決まる（render を書かなくてよい）
  def index
    load_posts
    @post = Post.new
  end

  def create
    @post = Post.new(post_params)
    if @post.save
      redirect_to root_path(anchor: "post-#{@post.id}"), status: :see_other   # PRG。303（既定は 302）
    else
      # Laravel はリダイレクトして次の表示でエラーを出すが、Rails の流儀は同じリクエストで一覧を描き直して 422
      # @post は弾かれたもの（エラーと入力を持つ）のまま、一覧だけ読み直す
      load_posts
      render :index, status: :unprocessable_entity
    end
  end

  private

  def load_posts
    @posts = Post.select(:id, :name, :body, :created_at).order(id: :desc).limit(20)
  end

  # 受け取ってよい項目だけ通す（strong parameters。Laravel の $fillable に当たる）。
  # post[name] のような形で届き、post が無い・形が違う時は 400 にする
  def post_params
    params.expect(post: [ :name, :body ])
  end
end
