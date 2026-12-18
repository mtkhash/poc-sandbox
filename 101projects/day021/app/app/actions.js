'use server';
// このファイルの関数は Server Action。ブラウザからは「POST / ＋ Next-Action ヘッダー（関数の ID）」で呼ばれる。
// フォームの外からも直接 POST で呼べるので、引数は信じずに確かめる（day19 の text() と同じ）

import { updateTag } from 'next/cache';
import { supabaseWriter } from '@/lib/supabase';

export async function createPost(prev, formData) {
  const errors = {};
  const name = text(formData.get('name'), 'name', 30, errors) || '名無しさん';
  const body = text(formData.get('body'), 'body', 500, errors);
  const deleteKey = text(formData.get('delete_key'), 'delete_key', 16, errors);
  if (!body && !errors.body) errors.body = '本文を入れてください';
  if (Object.keys(errors).length) return { errors, values: { name, body } };

  // 削除キーのハッシュ化と INSERT は DB の関数（security definer）が行う。この関数を呼べるのは secret キーだけ
  const { error } = await supabaseWriter.rpc('create_post', { p_name: name, p_body: body, p_delete_key: deleteKey });
  if (error) {
    console.error('create_post:', error.code, error.message);   // 中身はログにだけ出す
    return { errors: { request: '投稿できませんでした' }, values: { name, body } };
  }
  // 最新のページの作り置きだけを捨てる。古いページはキーセットなので中身が変わらず、そのまま使う
  updateTag('posts:latest');
  return { ok: true };
}

export async function deletePost(id, key) {
  const postId = Number(id);
  if (!Number.isSafeInteger(postId) || typeof key !== 'string') return { ok: false };
  const { data, error } = await supabaseWriter.rpc('delete_post', { p_id: postId, p_delete_key: key });
  if (error) console.error('delete_post:', error.code, error.message);
  if (data !== true) return { ok: false };   // 「投稿がない」と「キーが違う」は言い分けない
  updateTag(`post:${postId}`);   // その投稿が載っているページの作り置きだけを捨てる
  return { ok: true };
}

function text(value, field, max, errors) {
  if (value === null) return '';
  // FormData の値は文字列か File。File（ファイルの添付）を送られても文字として扱わない
  if (typeof value !== 'string') { errors[field] = '文字で入れてください'; return ''; }
  if (!value.isWellFormed()) { errors[field] = '文字コードが正しくありません'; return ''; }
  const v = value.trim();
  if ([...v].length > max) errors[field] = `${max}文字以内にしてください`;   // 文字の数で数える（DB の char_length と同じ）
  return v;
}
