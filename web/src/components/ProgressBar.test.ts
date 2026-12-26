import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ProgressBar from './ProgressBar.vue'

describe('ProgressBar', () => {
  it('clamps negative and over-100 percentages to 0% and 100%', () => {
    const low = mount(ProgressBar, { props: { percent: -10 } })
    expect((low.find('.progress-fill').element as HTMLElement).style.width).toBe('0%')
    low.unmount()

    const high = mount(ProgressBar, { props: { percent: 150 } })
    expect((high.find('.progress-fill').element as HTMLElement).style.width).toBe('100%')
    high.unmount()
  })
})
