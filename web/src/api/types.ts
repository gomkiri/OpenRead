export interface User { id: number; username: string; role: 'admin' | 'reader' }
export interface BookMeta {
  id: number; title: string; author: string; has_cover: boolean
  chapter_idx: number; sentence_idx: number; percent: number
}
export interface ChapterMeta { index: number; title: string }
export interface ChapterContent { title: string; html: string }
export interface Progress { chapter_idx: number; sentence_idx: number; percent: number }
export interface WordInfo {
  word: string; phonetic: string; definition: string
  translation: string; levels: string[]
  suffix_removed?: boolean
}
export interface Preferences {
  font_size: number; line_height: number; para_gap: number
  page_width: number; theme: 'light' | 'sepia' | 'dark-soft' | 'dark'
  level: 'gk' | 'cet4' | 'cet6' | 'ky' | 'toefl' | 'ielts' | 'gre'
}
export interface Explanation { structure: string; collocations: string }
