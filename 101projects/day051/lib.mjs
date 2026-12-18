import pg from 'pg'
import { pipeline } from '@huggingface/transformers'

export const MODEL = 'Xenova/multilingual-e5-small'

export const connect = async () => {
  const client = new pg.Client({ connectionString: 'postgres://app:app@127.0.0.1:5451/search' })
  await client.connect()
  return client
}

// e5 は文章に passage: を、質問に query: を付けて埋め込むモデル
export const embedder = async () => {
  const fe = await pipeline('feature-extraction', MODEL, { dtype: 'q8' })
  const embed = async (texts) => (await fe(texts, { pooling: 'mean', normalize: true })).tolist()
  return { fe, embed, tokens: (text) => fe.tokenizer(text).input_ids.size }
}
