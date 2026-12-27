import { afterEach, expect, it, vi } from 'vitest'
import { ApiError, api } from '../api/client'
import { useReaderLookup } from './readerLookup'

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

function selectedWord() {
  const body = document.createElement('p')
  body.innerHTML = '<span data-s="0" data-w="unlisted">Unlisted</span> word.'
  const word = body.querySelector('span')!
  const event = new MouseEvent('click')
  Object.defineProperty(event, 'target', { value: word })
  return event
}

it.each(['word not found', 'dictionary not loaded'])('requires an explicit online action after %s', async (error) => {
  vi.useFakeTimers()
  const translate = vi.spyOn(api, 'translate').mockResolvedValue({ translation: '未收录' })
  vi.spyOn(api, 'lookup').mockRejectedValue(new ApiError(404, error))
  const reader = useReaderLookup(true)
  reader.click(selectedWord())
  await vi.advanceTimersByTimeAsync(250)
  expect(reader.result.value?.kind).toBe('word')
  expect(reader.error.value).toBeTruthy()
  expect(translate).not.toHaveBeenCalled()
  await reader.translateCurrent()
  expect(translate).toHaveBeenCalledExactlyOnceWith('unlisted')
})

it('opens a sentence without automatically translating or explaining it', () => {
  const translate = vi.spyOn(api, 'translate')
  const explain = vi.spyOn(api, 'explain')
  const reader = useReaderLookup(true)
  reader.doubleClick(selectedWord())
  expect(reader.result.value?.kind).toBe('sentence')
  expect(translate).not.toHaveBeenCalled()
  expect(explain).not.toHaveBeenCalled()
})
