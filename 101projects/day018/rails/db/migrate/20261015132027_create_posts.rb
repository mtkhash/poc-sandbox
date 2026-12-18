# Laravel のマイグレーションと同じ役目。bin/rails db:migrate が実行し、実行済みかは schema_migrations テーブルに記録する
class CreatePosts < ActiveRecord::Migration[8.1]
  def change
    create_table :posts do |t|          # id（BIGINT の主キー）は書かなくても付く
      t.string :name, limit: 30, null: false
      t.string :body, limit: 500, null: false
      t.timestamps                      # created_at・updated_at（NOT NULL。保存の時に Active Record が入れる）
    end
  end
end
