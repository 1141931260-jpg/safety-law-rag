import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { extractDocumentGraph, getKnowledgeGraph, resetDocumentGraph } from '../api/graph';
import type { DocumentItem } from '../types/document';
import type { GraphEdge, GraphNode, GraphResponse } from '../types/graph';
import { displayTitle } from '../utils/title';

const TYPE_COLORS: Record<string, string> = {
  法规标准: '#f06a6a',
  监管机构: '#3b82f6',
  责任主体: '#f59e0b',
  重点领域: '#8b74d9',
  管控措施: '#34b88d',
  法律责任: '#ec6ea5',
  核心条款: '#2998d6',
};

function colorForType(type: string) {
  return TYPE_COLORS[type] ?? '#64748b';
}

interface SimNode extends GraphNode {
  x: number;
  y: number;
  vx: number;
  vy: number;
  r: number;
  // Smooth animated visual states (interpolated at 60fps -> zero flicker!)
  renderAlpha: number;
  renderScale: number;
  renderHalo: number;
  labelAlpha: number;
  birthScale: number;
}

interface SimEdge extends GraphEdge {
  renderAlpha: number;
  renderHighlight: number;
}

interface Props {
  documents: DocumentItem[];
  initialDocumentId?: string;
  onOpenDocument: (documentId: string) => void;
  onDocumentsChanged?: () => void;
}

export default function KnowledgeGraphView({
  documents,
  initialDocumentId = '',
  onOpenDocument,
  onDocumentsChanged,
}: Props) {
  const [scopeDocId, setScopeDocId] = useState(initialDocumentId);
  const [searchQuery, setSearchQuery] = useState('');
  const [graph, setGraph] = useState<GraphResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [extracting, setExtracting] = useState(false);
  const [error, setError] = useState('');
  const [hiddenTypes, setHiddenTypes] = useState<Set<string>>(new Set());
  const [selectedNodeId, setSelectedNodeId] = useState('');

  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const simNodesRef = useRef<SimNode[]>([]);
  const simEdgesRef = useRef<SimEdge[]>([]);

  // Current & target camera for silky-smooth zoom/pan/focus glide
  const camRef = useRef({ x: 0, y: 0, zoom: 1 });
  const targetCamRef = useRef({ x: 0, y: 0, zoom: 1 });

  const hoverNodeRef = useRef<string>('');
  const selectedNodeRef = useRef<string>('');
  const dragRef = useRef<{
    mode: 'none' | 'pan' | 'node';
    nodeId: string;
    startX: number;
    startY: number;
    camStartX: number;
    camStartY: number;
    moved: boolean;
  }>({ mode: 'none', nodeId: '', startX: 0, startY: 0, camStartX: 0, camStartY: 0, moved: false });
  const alphaRef = useRef(1);
  const timeRef = useRef(0);

  useEffect(() => {
    setScopeDocId(initialDocumentId);
  }, [initialDocumentId]);

  useEffect(() => {
    selectedNodeRef.current = selectedNodeId;
  }, [selectedNodeId]);

  const loadGraph = useCallback(async (docId: string, q: string) => {
    setLoading(true);
    setError('');
    try {
      const data = await getKnowledgeGraph({
        document_id: docId || undefined,
        q: q.trim() || undefined,
        limit: docId ? 180 : 125,
      });
      setGraph(data);
      setSelectedNodeId('');
      setHiddenTypes(new Set());
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载知识图谱失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      loadGraph(scopeDocId, searchQuery);
    }, 180);
    return () => window.clearTimeout(timer);
  }, [scopeDocId, searchQuery, loadGraph]);

  const visibleData = useMemo(() => {
    if (!graph) return { nodes: [] as GraphNode[], edges: [] as GraphEdge[] };
    const nodes = graph.nodes.filter((n) => !hiddenTypes.has(n.type));
    const kept = new Set(nodes.map((n) => n.id));
    const edges = graph.edges.filter((e) => kept.has(e.source) && kept.has(e.target));
    return { nodes, edges };
  }, [graph, hiddenTypes]);

  const focusCameraOnNode = useCallback((nodeId: string, gentleZoom?: number) => {
    const target = simNodesRef.current.find((n) => n.id === nodeId);
    if (!target) return;
    const nextZoom = gentleZoom ?? Math.max(targetCamRef.current.zoom, 1.02);
    // Offset slightly left (-90px) so the right floating inspector panel doesn't cover the focused node
    targetCamRef.current = {
      x: -target.x * nextZoom - 90,
      y: -target.y * nextZoom,
      zoom: nextZoom,
    };
  }, []);

  // Initialize force simulation positions whenever visible graph changes
  useEffect(() => {
    const { nodes, edges } = visibleData;
    const prevById = new Map(simNodesRef.current.map((n) => [n.id, n]));
    const count = Math.max(1, nodes.length);
    const baseRadius = Math.min(390, 150 + Math.sqrt(count) * 32);

    const simNodes: SimNode[] = nodes.map((n, idx) => {
      const existing = prevById.get(n.id);
      const radius = Math.min(30, Math.max(10.5, 9 + Math.sqrt(Math.max(1, n.degree)) * 3.8));
      if (existing) {
        return {
          ...n,
          x: existing.x,
          y: existing.y,
          vx: 0,
          vy: 0,
          r: radius,
          renderAlpha: existing.renderAlpha,
          renderScale: existing.renderScale,
          renderHalo: existing.renderHalo,
          labelAlpha: existing.labelAlpha,
          birthScale: existing.birthScale,
        };
      }
      const angle = idx * 2.3999632;
      const dist = idx === 0 && n.degree > 4 ? 0 : baseRadius * Math.sqrt((idx + 0.5) / count);
      return {
        ...n,
        x: Math.cos(angle) * dist,
        y: Math.sin(angle) * dist,
        vx: 0,
        vy: 0,
        r: radius,
        renderAlpha: 0,
        renderScale: 1,
        renderHalo: 0,
        labelAlpha: 0,
        birthScale: 0.25,
      };
    });

    const simEdges: SimEdge[] = edges.map((e) => ({
      ...e,
      renderAlpha: 0,
      renderHighlight: 0,
    }));

    simNodesRef.current = simNodes;
    simEdgesRef.current = simEdges;
    const initZoom = count > 75 ? 0.74 : count > 35 ? 0.88 : 1.02;
    targetCamRef.current = { x: 0, y: 0, zoom: initZoom };
    camRef.current = { x: 0, y: 0, zoom: initZoom * 0.92 };
    alphaRef.current = 1.0;
  }, [visibleData]);

  // 60fps Force Physics + Smooth Lerp Visual Transitions + HiDPI Canvas Render Loop
  useEffect(() => {
    let rafId = 0;

    function stepPhysics() {
      const nodes = simNodesRef.current;
      const edges = simEdgesRef.current;
      if (nodes.length === 0) return;

      const alpha = alphaRef.current;
      if (alpha < 0.005 && dragRef.current.mode !== 'node') return;

      const byId = new Map<string, SimNode>();
      for (const n of nodes) byId.set(n.id, n);

      // Generous spacing so labels stay crisp and uncrowded
      const repulsion = nodes.length > 80 ? 4400 : 6200;
      const idealLen = nodes.length > 80 ? 135 : 162;

      for (let i = 0; i < nodes.length; i += 1) {
        const a = nodes[i];
        for (let j = i + 1; j < nodes.length; j += 1) {
          const b = nodes[j];
          let dx = b.x - a.x;
          let dy = b.y - a.y;
          let distSq = dx * dx + dy * dy;
          if (distSq < 1) {
            dx = (Math.random() - 0.5) * 2;
            dy = (Math.random() - 0.5) * 2;
            distSq = dx * dx + dy * dy;
          }
          if (distSq > 360000) continue;
          const dist = Math.sqrt(distSq);
          const minSep = a.r + b.r + 30;
          let force = (repulsion / distSq) * alpha;
          if (dist < minSep) {
            force += (minSep - dist) * 0.28;
          }
          const fx = (dx / dist) * force;
          const fy = (dy / dist) * force;
          a.vx -= fx;
          a.vy -= fy;
          b.vx += fx;
          b.vy += fy;
        }
      }

      for (const e of edges) {
        const src = byId.get(e.source);
        const dst = byId.get(e.target);
        if (!src || !dst) continue;
        const dx = dst.x - src.x;
        const dy = dst.y - src.y;
        const dist = Math.max(1, Math.sqrt(dx * dx + dy * dy));
        const targetLen = idealLen + (src.r + dst.r) * 0.9;
        const force = (dist - targetLen) * 0.02 * alpha;
        const fx = (dx / dist) * force;
        const fy = (dy / dist) * force;
        src.vx += fx;
        src.vy += fy;
        dst.vx -= fx;
        dst.vy -= fy;
      }

      const draggedId = dragRef.current.mode === 'node' ? dragRef.current.nodeId : '';
      for (const n of nodes) {
        if (n.id === draggedId) {
          n.vx = 0;
          n.vy = 0;
          continue;
        }
        n.vx += -n.x * 0.0065 * alpha;
        n.vy += -n.y * 0.0065 * alpha;
        n.vx *= 0.83;
        n.vy *= 0.83;
        n.x += Math.max(-16, Math.min(16, n.vx));
        n.y += Math.max(-16, Math.min(16, n.vy));
      }

      alphaRef.current = Math.max(0.003, alpha * 0.986);
    }

    function draw() {
      timeRef.current += 0.016;
      const now = timeRef.current;

      // Smooth camera interpolation (butter-smooth pan/zoom/focus)
      const cam = camRef.current;
      const tCam = targetCamRef.current;
      const camEase = dragRef.current.mode === 'pan' ? 0.55 : 0.14;
      cam.x += (tCam.x - cam.x) * camEase;
      cam.y += (tCam.y - cam.y) * camEase;
      cam.zoom += (tCam.zoom - cam.zoom) * 0.16;

      const canvas = canvasRef.current;
      const container = containerRef.current;
      if (!canvas || !container) return;

      const dpr = window.devicePixelRatio || 1;
      const w = container.clientWidth;
      const h = container.clientHeight;
      if (w === 0 || h === 0) return;

      if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(h * dpr)) {
        canvas.width = Math.round(w * dpr);
        canvas.height = Math.round(h * dpr);
      }

      const ctx = canvas.getContext('2d');
      if (!ctx) return;

      ctx.save();
      ctx.scale(dpr, dpr);
      ctx.clearRect(0, 0, w, h);

      // Subtle Yuxi-style dotted grid background
      const gridStep = 28 * cam.zoom;
      if (gridStep >= 10) {
        ctx.fillStyle = '#dde5f0';
        const offsetX = (((w / 2 + cam.x) % gridStep) + gridStep) % gridStep;
        const offsetY = (((h / 2 + cam.y) % gridStep) + gridStep) % gridStep;
        for (let gx = offsetX; gx < w; gx += gridStep) {
          for (let gy = offsetY; gy < h; gy += gridStep) {
            ctx.beginPath();
            ctx.arc(gx, gy, 1, 0, Math.PI * 2);
            ctx.fill();
          }
        }
      }

      ctx.translate(w / 2 + cam.x, h / 2 + cam.y);
      ctx.scale(cam.zoom, cam.zoom);

      const nodes = simNodesRef.current;
      const edges = simEdgesRef.current;
      const byId = new Map<string, SimNode>();
      for (const n of nodes) byId.set(n.id, n);

      const focusId = selectedNodeRef.current || hoverNodeRef.current;
      const neighborSet = new Set<string>();
      if (focusId) {
        neighborSet.add(focusId);
        for (const e of edges) {
          if (e.source === focusId) neighborSet.add(e.target);
          if (e.target === focusId) neighborSet.add(e.source);
        }
      }

      // Smoothly interpolate edge alpha & highlight (no harsh 1-frame flicker!)
      const showAllEdgeLabels = edges.length <= 65 || cam.zoom >= 1.08;
      for (const e of edges) {
        const src = byId.get(e.source);
        const dst = byId.get(e.target);
        if (!src || !dst) continue;

        const isFocusedEdge = Boolean(focusId) && (e.source === focusId || e.target === focusId);
        const targetAlpha = !focusId ? 0.62 : isFocusedEdge ? 0.92 : 0.14;
        const targetHL = isFocusedEdge ? 1 : 0;

        e.renderAlpha += (targetAlpha - e.renderAlpha) * 0.14;
        e.renderHighlight += (targetHL - e.renderHighlight) * 0.14;

        const dx = dst.x - src.x;
        const dy = dst.y - src.y;
        const dist = Math.max(1, Math.sqrt(dx * dx + dy * dy));
        const ux = dx / dist;
        const uy = dy / dist;

        const srcR = src.r * src.renderScale * src.birthScale;
        const dstR = dst.r * dst.renderScale * dst.birthScale;
        const sx = src.x + ux * (srcR + 2);
        const sy = src.y + uy * (srcR + 2);
        const ex = dst.x - ux * (dstR + 6);
        const ey = dst.y - uy * (dstR + 6);

        // Interpolate color smoothly between slate and vibrant blue
        const hl = e.renderHighlight;
        const rCol = Math.round(148 + (37 - 148) * hl);
        const gCol = Math.round(163 + (99 - 163) * hl);
        const bCol = Math.round(184 + (235 - 184) * hl);

        ctx.beginPath();
        ctx.moveTo(sx, sy);
        ctx.lineTo(ex, ey);
        ctx.strokeStyle = `rgba(${rCol}, ${gCol}, ${bCol}, ${e.renderAlpha.toFixed(3)})`;
        ctx.lineWidth = 1.1 + hl * 0.9;
        ctx.stroke();

        // Arrowhead
        const headLen = 6 + hl * 1.2;
        const angle = Math.atan2(dy, dx);
        ctx.beginPath();
        ctx.moveTo(ex, ey);
        ctx.lineTo(ex - headLen * Math.cos(angle - Math.PI / 7), ey - headLen * Math.sin(angle - Math.PI / 7));
        ctx.lineTo(ex - headLen * Math.cos(angle + Math.PI / 7), ey - headLen * Math.sin(angle + Math.PI / 7));
        ctx.closePath();
        ctx.fillStyle = `rgba(${rCol}, ${gCol}, ${bCol}, ${Math.min(1, e.renderAlpha * 1.15).toFixed(3)})`;
        ctx.fill();

        // Subtle flowing energy particle along highlighted edges (alive, fluid feedback!)
        if (hl > 0.25 && dist > 40) {
          const flowT = (now * 0.55 + (e.source.charCodeAt(0) % 7) * 0.13) % 1;
          const px = sx + (ex - sx) * flowT;
          const py = sy + (ey - sy) * flowT;
          ctx.beginPath();
          ctx.arc(px, py, 2.3 * hl, 0, Math.PI * 2);
          ctx.fillStyle = `rgba(37, 99, 235, ${(0.85 * hl).toFixed(3)})`;
          ctx.fill();
        }

        // Smoothly faded relation label
        const labelAlpha = showAllEdgeLabels ? e.renderAlpha : hl * e.renderAlpha;
        if (labelAlpha > 0.18) {
          const mx = (sx + ex) / 2;
          const my = (sy + ey) / 2;
          ctx.save();
          ctx.globalAlpha = Math.min(1, labelAlpha * 1.2);
          ctx.translate(mx, my);
          let textAngle = angle;
          if (textAngle > Math.PI / 2 || textAngle < -Math.PI / 2) {
            textAngle += Math.PI;
          }
          ctx.rotate(textAngle);
          ctx.font = '500 9.5px "Noto Sans SC", "Microsoft YaHei", sans-serif';
          ctx.textAlign = 'center';
          ctx.textBaseline = 'bottom';
          ctx.lineWidth = 2.6;
          ctx.strokeStyle = 'rgba(250, 252, 255, 0.9)';
          ctx.strokeText(e.relation, 0, -2.5);
          ctx.fillStyle = hl > 0.4 ? '#1e3a8a' : '#64748b';
          ctx.fillText(e.relation, 0, -2.5);
          ctx.restore();
        }
      }

      // Smoothly interpolate node alpha, scale, halo, birth bloom, and label opacity
      for (const n of nodes) {
        const isSelected = n.id === selectedNodeRef.current;
        const isHovered = n.id === hoverNodeRef.current;
        const isNeighbor = !focusId || neighborSet.has(n.id);

        const targetAlpha = isNeighbor ? 1.0 : 0.22;
        const targetScale = isSelected ? 1.15 : isHovered ? 1.1 : isNeighbor && focusId ? 1.03 : 0.96;
        const targetHalo = isSelected ? 1.0 : isHovered ? 0.72 : 0;
        const wantLabel = isNeighbor && (n.r >= 12 || cam.zoom >= 0.85 || isHovered || isSelected || Boolean(focusId));
        const targetLabelAlpha = wantLabel ? 1.0 : 0.0;

        n.birthScale += (1 - n.birthScale) * 0.14;
        n.renderAlpha += (targetAlpha - n.renderAlpha) * 0.14;
        n.renderScale += (targetScale - n.renderScale) * 0.16;
        n.renderHalo += (targetHalo - n.renderHalo) * 0.15;
        n.labelAlpha += (targetLabelAlpha - n.labelAlpha) * 0.15;

        const color = colorForType(n.type);
        const drawR = n.r * n.renderScale * n.birthScale;

        ctx.save();
        ctx.globalAlpha = Math.max(0.01, n.renderAlpha);

        // Pulsing ripple ring around active selected node
        if (isSelected) {
          const pulse = (now * 0.9) % 1;
          const rippleR = drawR + 4 + pulse * 14;
          ctx.beginPath();
          ctx.arc(n.x, n.y, rippleR, 0, Math.PI * 2);
          ctx.strokeStyle = color;
          ctx.globalAlpha = (1 - pulse) * 0.42;
          ctx.lineWidth = 2;
          ctx.stroke();
          ctx.globalAlpha = Math.max(0.01, n.renderAlpha);
        }

        // Smooth glow halo on hover/select
        if (n.renderHalo > 0.02) {
          ctx.beginPath();
          ctx.arc(n.x, n.y, drawR + 6.5 * n.renderHalo, 0, Math.PI * 2);
          ctx.fillStyle = `${color}2b`;
          ctx.fill();
        }

        // Subtle node drop shadow for depth
        ctx.beginPath();
        ctx.arc(n.x, n.y + 1.5, drawR, 0, Math.PI * 2);
        ctx.fillStyle = 'rgba(15, 35, 66, 0.08)';
        ctx.fill();

        // Main node body
        ctx.beginPath();
        ctx.arc(n.x, n.y, drawR, 0, Math.PI * 2);
        ctx.fillStyle = color;
        ctx.fill();
        ctx.lineWidth = isSelected ? 2.6 : 1.8;
        ctx.strokeStyle = isSelected ? '#0f2342' : '#ffffff';
        ctx.stroke();

        // Smoothly faded node label
        if (n.labelAlpha > 0.06) {
          ctx.globalAlpha = Math.min(1, n.renderAlpha * n.labelAlpha);
          const label = n.label.length > 12 && !isSelected && !isHovered ? `${n.label.slice(0, 11)}…` : n.label;
          ctx.font = `${isSelected || n.r >= 18 ? '600' : '500'} ${n.r >= 18 ? 11.5 : 10.5}px "Noto Sans SC", "Microsoft YaHei", sans-serif`;
          ctx.textAlign = 'center';
          ctx.textBaseline = 'top';
          ctx.lineWidth = 3.2;
          ctx.strokeStyle = 'rgba(255,255,255,0.94)';
          ctx.strokeText(label, n.x, n.y + drawR + 4.5);
          ctx.fillStyle = isSelected ? '#0f172a' : '#334155';
          ctx.fillText(label, n.x, n.y + drawR + 4.5);
        }

        ctx.restore();
      }

      ctx.restore();
    }

    function loop() {
      stepPhysics();
      draw();
      rafId = window.requestAnimationFrame(loop);
    }

    rafId = window.requestAnimationFrame(loop);
    return () => window.cancelAnimationFrame(rafId);
  }, []);

  function screenToWorld(clientX: number, clientY: number) {
    const canvas = canvasRef.current;
    if (!canvas) return { x: 0, y: 0 };
    const rect = canvas.getBoundingClientRect();
    const sx = clientX - rect.left;
    const sy = clientY - rect.top;
    const cam = camRef.current;
    return {
      x: (sx - rect.width / 2 - cam.x) / cam.zoom,
      y: (sy - rect.height / 2 - cam.y) / cam.zoom,
    };
  }

  function findNodeAt(clientX: number, clientY: number): SimNode | null {
    const { x, y } = screenToWorld(clientX, clientY);
    const nodes = simNodesRef.current;
    for (let i = nodes.length - 1; i >= 0; i -= 1) {
      const n = nodes[i];
      const dx = x - n.x;
      const dy = y - n.y;
      const hitR = n.r * n.renderScale + 6;
      if (dx * dx + dy * dy <= hitR * hitR) {
        return n;
      }
    }
    return null;
  }

  function onPointerDown(e: React.PointerEvent<HTMLCanvasElement>) {
    const hit = findNodeAt(e.clientX, e.clientY);
    if (hit) {
      dragRef.current = {
        mode: 'node',
        nodeId: hit.id,
        startX: e.clientX,
        startY: e.clientY,
        camStartX: targetCamRef.current.x,
        camStartY: targetCamRef.current.y,
        moved: false,
      };
      alphaRef.current = Math.max(alphaRef.current, 0.35);
    } else {
      dragRef.current = {
        mode: 'pan',
        nodeId: '',
        startX: e.clientX,
        startY: e.clientY,
        camStartX: targetCamRef.current.x,
        camStartY: targetCamRef.current.y,
        moved: false,
      };
    }
    e.currentTarget.setPointerCapture(e.pointerId);
  }

  function onPointerMove(e: React.PointerEvent<HTMLCanvasElement>) {
    const d = dragRef.current;
    if (d.mode === 'none') {
      const hit = findNodeAt(e.clientX, e.clientY);
      hoverNodeRef.current = hit?.id ?? '';
      e.currentTarget.style.cursor = hit ? 'pointer' : 'grab';
      return;
    }

    const dx = e.clientX - d.startX;
    const dy = e.clientY - d.startY;
    if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
      d.moved = true;
    }

    if (d.mode === 'pan') {
      targetCamRef.current.x = d.camStartX + dx;
      targetCamRef.current.y = d.camStartY + dy;
      e.currentTarget.style.cursor = 'grabbing';
    } else if (d.mode === 'node') {
      const world = screenToWorld(e.clientX, e.clientY);
      const target = simNodesRef.current.find((n) => n.id === d.nodeId);
      if (target) {
        target.x = world.x;
        target.y = world.y;
        target.vx = 0;
        target.vy = 0;
        alphaRef.current = Math.max(alphaRef.current, 0.22);
      }
    }
  }

  function onPointerUp(e: React.PointerEvent<HTMLCanvasElement>) {
    const d = dragRef.current;
    if (!d.moved) {
      if (d.mode === 'node') {
        const nextId = selectedNodeRef.current === d.nodeId ? '' : d.nodeId;
        setSelectedNodeId(nextId);
        if (nextId) {
          focusCameraOnNode(nextId);
        }
      } else {
        setSelectedNodeId('');
      }
    }
    dragRef.current.mode = 'none';
    dragRef.current.nodeId = '';
    if (e.currentTarget.hasPointerCapture(e.pointerId)) {
      e.currentTarget.releasePointerCapture(e.pointerId);
    }
  }

  function onWheel(e: React.WheelEvent<HTMLCanvasElement>) {
    e.preventDefault();
    const factor = e.deltaY < 0 ? 1.12 : 0.89;
    targetCamRef.current.zoom = Math.max(0.32, Math.min(2.6, targetCamRef.current.zoom * factor));
  }

  function zoomBy(factor: number) {
    targetCamRef.current.zoom = Math.max(0.32, Math.min(2.6, targetCamRef.current.zoom * factor));
  }

  function resetCamera() {
    setSelectedNodeId('');
    targetCamRef.current = { x: 0, y: 0, zoom: visibleData.nodes.length > 75 ? 0.74 : 0.94 };
    alphaRef.current = Math.max(alphaRef.current, 0.45);
  }

  function toggleType(t: string) {
    setHiddenTypes((prev) => {
      const next = new Set(prev);
      if (next.has(t)) next.delete(t);
      else next.add(t);
      return next;
    });
  }

  function selectAndFocusNode(nodeId: string) {
    setSelectedNodeId(nodeId);
    focusCameraOnNode(nodeId);
  }

  async function handleAIExtract() {
    if (!scopeDocId || extracting) return;
    setExtracting(true);
    setError('');
    try {
      const res = await extractDocumentGraph(scopeDocId);
      setGraph(res);
      setSelectedNodeId('');
      setHiddenTypes(new Set());
      onDocumentsChanged?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'AI 深度建图失败');
    } finally {
      setExtracting(false);
    }
  }

  async function handleResetAI() {
    if (!scopeDocId || extracting) return;
    await resetDocumentGraph(scopeDocId);
    onDocumentsChanged?.();
    await loadGraph(scopeDocId, searchQuery);
  }

  const selectedNode = useMemo(
    () => visibleData.nodes.find((n) => n.id === selectedNodeId) ?? null,
    [visibleData.nodes, selectedNodeId],
  );

  const selectedRelations = useMemo(() => {
    if (!selectedNode) return [];
    const byId = new Map(visibleData.nodes.map((n) => [n.id, n]));
    return visibleData.edges
      .filter((e) => e.source === selectedNode.id || e.target === selectedNode.id)
      .map((e) => {
        const outgoing = e.source === selectedNode.id;
        const other = byId.get(outgoing ? e.target : e.source);
        return { edge: e, outgoing, other };
      })
      .filter((x) => Boolean(x.other));
  }, [selectedNode, visibleData]);

  return (
    <div className="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-[#fafcff]">
      {/* Top Graph Controls */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-slate-200/80 bg-white px-5 py-2.5">
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="relative flex items-center">
            <select
              value={scopeDocId}
              onChange={(e) => setScopeDocId(e.target.value)}
              className="h-8 max-w-[300px] appearance-none rounded-lg border border-slate-200 bg-slate-50 pl-3 pr-7 text-xs font-semibold text-[#0f2342] outline-none transition hover:border-slate-300 focus:border-blue-400 focus:bg-white"
            >
              <option value="">全库全景知识图谱（{documents.length} 部法规）</option>
              {documents.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.has_ai_graph ? '✨ ' : ''}
                  {displayTitle(d.title)}
                </option>
              ))}
            </select>
            <span className="pointer-events-none absolute right-2 text-[10px] text-slate-500">▾</span>
          </div>

          {scopeDocId ? (
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={extracting}
                onClick={handleAIExtract}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-gradient-to-r from-[#122d54] to-[#1d4ed8] px-3 text-xs font-semibold text-white shadow-sm transition hover:brightness-110 active:scale-[0.98] disabled:opacity-50"
              >
                {extracting ? (
                  <>
                    <span className="h-3 w-3 animate-spin rounded-full border-2 border-white/30 border-t-white" />
                    <span>AI 正在深度抽取实体关系...</span>
                  </>
                ) : (
                  <span>✨ {graph?.has_ai_graph ? '重新 AI 深度建图' : 'AI 深度建图'}</span>
                )}
              </button>
              {graph?.has_ai_graph && (
                <>
                  <span className="rounded-full border border-blue-200 bg-blue-50 px-2 py-0.5 text-[11px] font-semibold text-blue-700">
                    AI 细粒度图谱已持久化
                  </span>
                  <button
                    type="button"
                    onClick={handleResetAI}
                    className="text-xs text-slate-400 transition hover:text-slate-600 hover:underline"
                  >
                    切回规则图谱
                  </button>
                </>
              )}
            </div>
          ) : (
            <span className="text-xs text-slate-400">
              毫秒级零 Token 全景建图 · 选择单部法规可开启「✨ AI 深度建图」
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          <div className="relative">
            <input
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="搜索实体/法规/领域聚焦..."
              className="h-8 w-52 rounded-lg border border-slate-200 bg-slate-50 pl-7 pr-6 text-xs outline-none transition focus:border-blue-400 focus:bg-white"
            />
            <svg
              viewBox="0 0 20 20"
              className="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
            >
              <circle cx="9" cy="9" r="6" />
              <path d="M13.5 13.5L17 17" strokeLinecap="round" />
            </svg>
            {searchQuery && (
              <button
                type="button"
                onClick={() => setSearchQuery('')}
                className="absolute right-2 top-1/2 -translate-y-1/2 text-xs text-slate-400 hover:text-slate-700"
              >
                ×
              </button>
            )}
          </div>
          <div className="flex overflow-hidden rounded-lg border border-slate-200 bg-white text-xs font-semibold text-slate-600">
            <button type="button" onClick={() => zoomBy(1.2)} className="px-2.5 py-1 transition hover:bg-slate-50 active:bg-slate-100" title="放大">
              +
            </button>
            <button
              type="button"
              onClick={() => zoomBy(0.82)}
              className="border-x border-slate-200 px-2.5 py-1 transition hover:bg-slate-50 active:bg-slate-100"
              title="缩小"
            >
              −
            </button>
            <button type="button" onClick={resetCamera} className="px-2.5 py-1 transition hover:bg-slate-50 active:bg-slate-100" title="重置视图">
              重置
            </button>
          </div>
        </div>
      </div>

      {/* Main Interactive Graph Canvas */}
      <div ref={containerRef} className="relative min-h-0 flex-1 overflow-hidden">
        <canvas
          ref={canvasRef}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={onPointerUp}
          onWheel={onWheel}
          className="block h-full w-full touch-none"
        />

        {error && (
          <div className="animate-fade-up absolute left-1/2 top-4 z-20 -translate-x-1/2 rounded-xl border border-red-200 bg-red-50 px-4 py-2 text-xs font-medium text-red-700 shadow">
            {error}
          </div>
        )}

        {loading && !graph && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-white/60 text-sm font-medium text-slate-500">
            正在构建知识图谱...
          </div>
        )}

        {/* Yuxi-style Floating Entity Types Legend Card (Top-Left) */}
        {graph && graph.type_stats.length > 0 && (
          <div className="animate-fade-up absolute left-4 top-4 z-10 w-48 rounded-2xl border border-slate-200/90 bg-white/95 p-3.5 shadow-[0_6px_24px_rgba(15,35,66,0.08)] backdrop-blur">
            <div className="mb-2.5 flex items-center justify-between">
              <span className="text-xs font-bold text-[#0f2342]">实体类型</span>
              {hiddenTypes.size > 0 && (
                <button
                  type="button"
                  onClick={() => setHiddenTypes(new Set())}
                  className="text-[11px] font-medium text-blue-600 hover:underline"
                >
                  全部显示
                </button>
              )}
            </div>
            <div className="space-y-1">
              {graph.type_stats.map((st) => {
                const hidden = hiddenTypes.has(st.type);
                return (
                  <button
                    key={st.type}
                    type="button"
                    onClick={() => toggleType(st.type)}
                    className={`flex w-full items-center justify-between rounded-lg px-2 py-1 text-xs transition-all duration-150 ${
                      hidden ? 'opacity-40 hover:bg-slate-50' : 'hover:bg-slate-50 active:scale-[0.98]'
                    }`}
                  >
                    <span className="flex items-center gap-2 font-medium text-slate-700">
                      <span
                        className="h-2.5 w-2.5 shrink-0 rounded-full transition-transform duration-150"
                        style={{ backgroundColor: colorForType(st.type) }}
                      />
                      <span>{st.type}</span>
                    </span>
                    <span className="font-mono text-xs font-semibold text-slate-900">{st.count}</span>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        {/* Yuxi-style Floating Stats Pill (Bottom-Left) */}
        {graph && (
          <div className="pointer-events-none absolute bottom-4 left-4 z-10 flex items-center gap-3 rounded-full border border-slate-200/90 bg-white/95 px-4 py-2 text-xs font-semibold text-[#0f2342] shadow-[0_4px_16px_rgba(15,35,66,0.08)] backdrop-blur">
            <span>
              实体 <span className="font-mono text-blue-700">{visibleData.nodes.length}</span>
            </span>
            <span className="h-3 w-px bg-slate-200" />
            <span>
              关系 <span className="font-mono text-blue-700">{visibleData.edges.length}</span>
            </span>
          </div>
        )}

        {/* Smooth Slide-In Floating Node Inspector Card (Top-Right on click) */}
        {selectedNode && (
          <div
            key={selectedNode.id}
            className="animate-slide-right absolute right-4 top-4 z-20 flex max-h-[calc(100%-32px)] w-80 flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white/95 shadow-[0_12px_36px_rgba(15,35,66,0.14)] backdrop-blur"
          >
            <div className="flex items-start justify-between gap-2 border-b border-slate-100 p-4">
              <div className="min-w-0">
                <div className="mb-1.5 flex items-center gap-2">
                  <span
                    className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-semibold text-white"
                    style={{ backgroundColor: colorForType(selectedNode.type) }}
                  >
                    {selectedNode.type}
                  </span>
                  {selectedNode.source === 'ai' && (
                    <span className="rounded-full bg-blue-50 px-1.5 py-0.5 text-[10px] font-semibold text-blue-700">
                      AI 抽取
                    </span>
                  )}
                </div>
                <h3 className="text-sm font-bold leading-snug text-[#0f2342]">{selectedNode.label}</h3>
                {selectedNode.summary && (
                  <p className="mt-1 text-xs leading-5 text-slate-500">{selectedNode.summary}</p>
                )}
              </div>
              <button
                type="button"
                onClick={() => setSelectedNodeId('')}
                className="rounded-lg p-1 text-xs text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
              >
                ✕
              </button>
            </div>

            <div className="light-scrollbar min-h-0 flex-1 overflow-y-auto p-3.5">
              <div className="mb-2 text-[11px] font-semibold text-slate-400">
                关联关系 ({selectedRelations.length})
              </div>
              <div className="space-y-1.5">
                {selectedRelations.map(({ edge, outgoing, other }) => (
                  <button
                    key={edge.id}
                    type="button"
                    onClick={() => other && selectAndFocusNode(other.id)}
                    className="flex w-full items-center justify-between gap-2 rounded-xl border border-slate-100 bg-slate-50/70 px-2.5 py-2 text-left text-xs transition-all duration-150 hover:border-blue-300 hover:bg-blue-50/50 active:scale-[0.98]"
                  >
                    <span className="shrink-0 rounded bg-white px-1.5 py-0.5 text-[10px] font-medium text-blue-700 shadow-xs">
                      {outgoing ? `→ ${edge.relation}` : `← ${edge.relation}`}
                    </span>
                    <span className="min-w-0 flex-1 truncate font-medium text-slate-700">{other?.label}</span>
                  </button>
                ))}
              </div>
            </div>

            {selectedNode.document_id && (
              <div className="flex items-center gap-2 border-t border-slate-100 bg-slate-50/70 p-3">
                <button
                  type="button"
                  onClick={() => onOpenDocument(selectedNode.document_id!)}
                  className="flex-1 rounded-xl bg-[#122d54] py-2 text-xs font-semibold text-white transition hover:bg-[#1b3f73] active:scale-[0.98]"
                >
                  阅读法规原文
                </button>
                {scopeDocId !== selectedNode.document_id && (
                  <button
                    type="button"
                    onClick={() => setScopeDocId(selectedNode.document_id!)}
                    className="rounded-xl border border-blue-200 bg-white px-3 py-2 text-xs font-semibold text-blue-700 transition hover:bg-blue-50 active:scale-[0.98]"
                  >
                    聚焦此法
                  </button>
                )}
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
