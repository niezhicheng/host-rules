<template>
  <div ref="surface" class="network-graph" aria-label="可交互网络拓扑图" />
</template>

<script setup lang="ts">
  import { init, use, type EChartsType } from 'echarts/core'
  import { GraphChart, type GraphSeriesOption } from 'echarts/charts'
  import { TooltipComponent } from 'echarts/components'
  import { CanvasRenderer } from 'echarts/renderers'
  import type { TopologyLink, TopologyNode } from '@/api/network-topology'
  import { useSettingStore } from '@/store/modules/setting'

  use([GraphChart, TooltipComponent, CanvasRenderer])

  const props = defineProps<{
    nodes: TopologyNode[]
    links: TopologyLink[]
    selected: string
  }>()
  const emit = defineEmits<{ select: [id: string] }>()
  const surface = ref<HTMLDivElement>()
  const settings = useSettingStore()
  let chart: EChartsType | undefined
  let observer: ResizeObserver | undefined

  function positions(nodes: TopologyNode[]) {
    const hosts = nodes
      .filter(({ kind }) => kind === 'host')
      .sort((a, b) => a.id.localeCompare(b.id))
    const peers = nodes
      .filter(({ kind }) => kind !== 'host')
      .sort((a, b) => a.id.localeCompare(b.id))
    const byId = new Map<string, [number, number]>()
    if (hosts.length === 1 && peers.length < 16) {
      byId.set(hosts[0].id, [500, 250])
      peers.forEach((node, index) => {
        const angle = (index / peers.length) * Math.PI * 2 - Math.PI / 2
        byId.set(node.id, [500 + 345 * Math.cos(angle), 250 + 175 * Math.sin(angle)])
      })
      return byId
    }

    function columns(items: TopologyNode[], start: number, gap: number) {
      const rows = Math.min(10, items.length)
      for (const [index, node] of items.entries()) {
        const column = Math.floor(index / rows)
        const row = index % rows
        const shown = Math.min(rows, items.length - column * rows)
        byId.set(node.id, [start + column * gap, ((row + 1) * 440) / (shown + 1)])
      }
    }
    columns(hosts, 120, 113)
    columns(peers, 600, 112)
    return byId
  }

  function render() {
    if (!chart) return
    const dark = settings.isDark
    const colors = {
      managed: dark ? '#789afe' : '#496add',
      local: dark ? '#42c4b0' : '#128a7c',
      external: dark ? '#efba74' : '#af681e',
      text: dark ? '#cbd5e1' : '#334155',
      muted: dark ? '#6684ad' : '#91a4c5',
      blocked: dark ? '#f88b87' : '#dc625c',
      outline: dark ? '#232c3c' : '#f4f7fc'
    }
    const layout = positions(props.nodes)
    const data: GraphSeriesOption['data'] = props.nodes.map((node) => {
      const [x, y] = layout.get(node.id) ?? [500, 250]
      const color = node.kind === 'host' ? colors.managed : colors[node.kind]
      const selected = node.id === props.selected
      const isHost = node.kind === 'host'
      return {
        id: node.id,
        name: node.id,
        x,
        y,
        value: node.records,
        symbol: isHost ? 'roundRect' : 'circle',
        symbolSize: isHost
          ? selected
            ? [26, 26]
            : [22, 22]
          : Math.min(17, 8 + Math.sqrt(node.records)),
        itemStyle: {
          color,
          opacity: isHost && !node.online ? 0.62 : 1,
          borderColor: colors.outline,
          borderWidth: selected ? 4 : 2,
          shadowBlur: selected ? 10 : 0,
          shadowColor: color
        },
        label: {
          show: props.nodes.length < 22 || isHost || selected,
          color: colors.text,
          position: x < 500 ? 'left' : 'right',
          width: 116,
          overflow: 'truncate',
          formatter: () => node.label
        },
        tooltip: { formatter: () => `${node.label}\n${node.records} 条连接记录` }
      }
    })
    const links: GraphSeriesOption['links'] = props.links.map((link) => ({
      source: link.source,
      target: link.target,
      value: link.records,
      lineStyle: {
        color: link.blocked ? colors.blocked : colors.muted,
        width: Math.min(4.2, 0.8 + Math.log2(link.records + 1) / 2.6),
        opacity: 0.7,
        curveness: 0.18
      },
      tooltip: { formatter: () => `${link.records} 条连接记录 · ${link.blocked} 条拒绝记录` }
    }))
    chart.setOption(
      {
        tooltip: { trigger: 'item', renderMode: 'richText', confine: true },
        series: [
          {
            type: 'graph',
            layout: 'none',
            roam: true,
            data,
            links,
            left: '10%',
            right: '10%',
            top: '11%',
            bottom: '11%',
            scaleLimit: { min: 0.5, max: 3 },
            edgeSymbol: ['none', 'arrow'],
            edgeSymbolSize: 6,
            emphasis: { focus: 'adjacency', label: { show: true } },
            animationDurationUpdate: 180
          }
        ]
      },
      { replaceMerge: ['series'] }
    )
  }

  onMounted(() => {
    if (!surface.value) return
    chart = init(surface.value)
    chart.on('click', (event) => {
      if (event.dataType === 'node' && typeof event.name === 'string') emit('select', event.name)
    })
    observer = new ResizeObserver(() => chart?.resize())
    observer.observe(surface.value)
    render()
  })
  watch(() => [props.nodes, props.links, props.selected, settings.isDark], render)
  onUnmounted(() => {
    observer?.disconnect()
    chart?.dispose()
  })
</script>

<style scoped>
  .network-graph {
    width: 100%;
    height: 430px;
    min-width: 0;
  }
  @media (max-width: 680px) {
    .network-graph {
      height: 335px;
    }
  }
</style>
