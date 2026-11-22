import { useEffect, useRef } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, LineChart, PieChart, GraphChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, LegendComponent, DataZoomComponent, MarkLineComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { useApp } from '@/lib/store'

echarts.use([BarChart, LineChart, PieChart, GraphChart, GridComponent, TooltipComponent, LegendComponent, DataZoomComponent, MarkLineComponent, CanvasRenderer])

/** Series palette of the glassy design system (primary, accent, healthy, warning, critical, violet). */
export const chartPalette = ['#8B9CFF', '#64D8FF', '#42D6A0', '#FFB454', '#FF5D62', '#C08CFF', '#7C8799']

// stable objects per theme so memoised chart options do not rebuild on every render
const darkColors = { text: '#96A1B6', line: 'rgba(255,255,255,0.08)', bg: 'transparent', tooltip: 'rgba(19,25,37,0.92)' }
const lightColors = { text: '#546076', line: 'rgba(15,23,42,0.09)', bg: 'transparent', tooltip: 'rgba(255,255,255,0.94)' }

export function useChartColors() {
  const theme = useApp((s) => s.theme)
  return theme === 'dark' ? darkColors : lightColors
}

/** Fills in palette and glass tooltip for options that do not set their own. */
function withTheme(option: any, c: ReturnType<typeof useChartColors>) {
  if (!option) return option
  const o = { color: chartPalette, ...option }
  if (o.tooltip && !o.tooltip.backgroundColor) {
    o.tooltip = {
      backgroundColor: c.tooltip,
      borderColor: c.line,
      textStyle: { color: c.text },
      extraCssText: 'backdrop-filter: blur(16px); border-radius: 12px; box-shadow: 0 12px 30px -12px rgba(0,0,0,.5);',
      ...o.tooltip,
    }
  }
  return o
}

export function baseOption(c: ReturnType<typeof useChartColors>) {
  return {
    backgroundColor: c.bg,
    textStyle: { color: c.text, fontFamily: 'inherit' },
    grid: { left: 44, right: 16, top: 28, bottom: 28 },
    tooltip: {
      trigger: 'axis',
      backgroundColor: c.tooltip,
      borderColor: c.line,
      textStyle: { color: c.text },
      extraCssText: 'backdrop-filter: blur(16px); border-radius: 12px; box-shadow: 0 12px 30px -12px rgba(0,0,0,.5);',
    },
    legend: { textStyle: { color: c.text }, top: 0, icon: 'roundRect', itemWidth: 10, itemHeight: 6 },
    xAxis: { axisLine: { lineStyle: { color: c.line } }, splitLine: { show: false }, axisLabel: { color: c.text } },
    yAxis: { axisLine: { show: false }, splitLine: { lineStyle: { color: c.line } }, axisLabel: { color: c.text } },
  }
}

export function Chart({ option, height = 240, onClick }: { option: any; height?: number; onClick?: (p: any) => void }) {
  const ref = useRef<HTMLDivElement>(null)
  const inst = useRef<echarts.ECharts | null>(null)
  const c = useChartColors()
  useEffect(() => {
    if (!ref.current) return
    inst.current = echarts.init(ref.current, undefined, { renderer: 'canvas' })
    const ro = new ResizeObserver(() => inst.current?.resize())
    ro.observe(ref.current)
    return () => {
      ro.disconnect()
      inst.current?.dispose()
      inst.current = null
    }
  }, [])
  useEffect(() => {
    inst.current?.setOption(withTheme(option, c), true)
  }, [option, c])
  useEffect(() => {
    const i = inst.current
    if (!i || !onClick) return
    i.on('click', onClick)
    return () => {
      i.off('click', onClick)
    }
  }, [onClick])
  return <div ref={ref} style={{ height, width: '100%' }} />
}
