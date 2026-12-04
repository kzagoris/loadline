import { describe, expect, it } from 'vitest'
import { addDays, endOfQuarter, isoWeek, mondayOf, startOfQuarter } from './dates'
import { band, percent, utilisation } from './utilisation'

describe('dates', () => {
  it('finds the Monday of a week', () => {
    expect(mondayOf('2026-12-04')).toBe('2026-11-30') // Friday
    expect(mondayOf('2026-12-06')).toBe('2026-11-30') // Sunday
    expect(mondayOf('2026-11-30')).toBe('2026-11-30')
  })

  it('adds days across month and year ends', () => {
    expect(addDays('2026-12-30', 3)).toBe('2027-01-02')
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28')
  })

  it('numbers ISO weeks, including week 53', () => {
    expect(isoWeek('2026-01-01')).toBe(1)
    expect(isoWeek('2026-12-28')).toBe(53)
    expect(isoWeek('2027-01-04')).toBe(1)
  })

  it('finds quarter bounds', () => {
    expect(startOfQuarter('2026-05-17')).toBe('2026-04-01')
    expect(endOfQuarter('2026-05-17')).toBe('2026-06-30')
    expect(endOfQuarter('2026-12-04')).toBe('2026-12-31')
  })
})

describe('utilisation', () => {
  it('is undefined without capacity', () => {
    expect(utilisation(10, 0)).toBeNull()
    expect(percent(null)).toBe('n/a')
  })

  it('bands the heatmap cells', () => {
    expect(band(0, 0)).toBe('none')
    expect(band(4, 0)).toBe('over') // work planned on a day off
    expect(band(0, 40)).toBe('idle')
    expect(band(20, 40)).toBe('low')
    expect(band(30, 40)).toBe('good')
    expect(band(40, 40)).toBe('full')
    expect(band(41, 40)).toBe('over')
  })
})
