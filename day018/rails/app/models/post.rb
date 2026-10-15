# クラス名 Post から、テーブル posts・主キー id・created_at/updated_at を規約で決める（Laravel の Eloquent と同じ）。
# 列（name・body）は、起動後に DB のテーブル定義を読んで決める（モデルに列を書かない）
class Post < ApplicationRecord
  # 前後の空白を取る（Laravel の TrimStrings に当たるものは既定ではない）。
  # Ruby の String#strip は全角の空白を取らないので、[[:space:]]（Unicode の空白）で取る
  normalizes :name, :body, with: ->(s) { s.gsub(/\A[[:space:]]+|[[:space:]]+\z/, "") }

  validates :body, presence: { message: "本文を入れてください" }, length: { maximum: 500, message: "本文は500文字以内にしてください" }
  validates :name, length: { maximum: 30, message: "名前は30文字以内にしてください" }

  # 名前が空なら名無しさん（day17 と同じ）。検証の前に入れる
  before_validation { self.name = "名無しさん" if name.blank? }
end
