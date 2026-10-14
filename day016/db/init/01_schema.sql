-- 掲示板のデータベースとテーブル、アプリ用のユーザーを作る（初めて起動した時に root で1回だけ動く）

CREATE DATABASE bbs;

CREATE TABLE bbs.posts (
    id              INT UNSIGNED NOT NULL AUTO_INCREMENT,  -- 1, 2, 3 … をMySQLが振る（day15では最後のIDに1を足していた）
    name            VARCHAR(30)  NOT NULL,                 -- 文字数で数える（バイトではない）
    body            VARCHAR(500) NOT NULL,
    delete_key_hash VARCHAR(255) NOT NULL,                 -- password_hash の結果（ステップ8）
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id)
) ENGINE = InnoDB;                                         -- 文字コードと照合順序は、サーバーの既定（utf8mb4・utf8mb4_0900_ai_ci）を使う

-- アプリ用のユーザー。'%' はどのホストからでも（Composeのネットワークの中の web から）つなげる、の意味
CREATE USER 'bbs_app'@'%' IDENTIFIED BY 'app-pass';
-- 掲示板に要る操作だけ。UPDATE（編集の機能はない）・テーブルを作り変える権限（CREATE・ALTER・DROP・INDEX）は渡さない
GRANT SELECT, INSERT, DELETE ON bbs.* TO 'bbs_app'@'%';
