-- データベースと、2人のユーザーを作る（初めて起動した時に root で1回だけ動く）。
-- day16/17 ではテーブルもここ（SQL）で作ったが、day18 ではテーブルは Laravel のマイグレーションが作る

CREATE DATABASE bbs;

-- マイグレーション用。テーブルを作り変える権限を持つ。artisan migrate の時だけ使う
CREATE USER 'bbs_migrate'@'%' IDENTIFIED BY 'migrate-pass';
GRANT ALL PRIVILEGES ON bbs.* TO 'bbs_migrate'@'%';

-- アプリ用（day16/17 と同じ考え方で、要る操作だけ）。day17 になかった UPDATE は、
-- Laravel の既定のセッション（sessions テーブルに保存し、毎回更新する）に要る
CREATE USER 'bbs_app'@'%' IDENTIFIED BY 'app-pass';
GRANT SELECT, INSERT, UPDATE, DELETE ON bbs.* TO 'bbs_app'@'%';

-- ステップ3: Rails 用のデータベース（同じ MySQL に別の DB として置く）。権限の分け方は Laravel と同じ
CREATE DATABASE bbs_rails;
GRANT ALL PRIVILEGES ON bbs_rails.* TO 'bbs_migrate'@'%';
GRANT SELECT, INSERT, UPDATE, DELETE ON bbs_rails.* TO 'bbs_app'@'%';

-- ステップ4: Django 用のデータベース
CREATE DATABASE bbs_django;
GRANT ALL PRIVILEGES ON bbs_django.* TO 'bbs_migrate'@'%';
GRANT SELECT, INSERT, UPDATE, DELETE ON bbs_django.* TO 'bbs_app'@'%';
