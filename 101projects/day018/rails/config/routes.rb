Rails.application.routes.draw do
  get "up" => "rails/health#show", as: :rails_health_check

  # 一覧と投稿だけ（薄いスライス）。resources は規約で GET /posts → index、POST /posts → create を作る
  resources :posts, only: [ :index, :create ]
  root "posts#index"   # GET / も一覧に
end
