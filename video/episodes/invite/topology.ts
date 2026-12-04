// The functions an outgoing call passes, where each sits, and the links
// between them. The caller's side is on the bottom row from the left;
// the callee (UE B) sits above the P-CSCF that serves it, and the
// databases (DNS, HSS) sit above the CSCF that asks them.
import { anchors as anchorsIn, type NodeDef, type Topology } from '../../src/map.ts';

const ROW = 560;
const TOP = 260;
export const NODES = {
  ueA: { role: '発信の端末', name: 'UE A', x: 270, y: ROW, w: 220, h: 180, shape: 'phone' },
  pcscf: { role: '網の窓口', name: 'P-CSCF', x: 720, y: ROW, w: 250, h: 160, shape: 'box' },
  scscf: { role: '通話の担当', name: 'S-CSCF', x: 1180, y: ROW, w: 250, h: 160, shape: 'box' },
  icscf: { role: '担当への案内', name: 'I-CSCF', x: 1640, y: ROW, w: 250, h: 160, shape: 'box' },
  ueB: { role: '着信の端末', name: 'UE B', x: 720, y: TOP, w: 230, h: 180, shape: 'phone' },
  dns: { role: '番号の辞書', name: 'DNS', x: 1180, y: TOP, w: 250, h: 160, shape: 'box' },
  hss: { role: '加入者情報', name: 'HSS', x: 1640, y: TOP, w: 300, h: 160, shape: 'db' },
} satisfies Record<string, NodeDef>;
export type NodeId = keyof typeof NODES;

export const topology: Topology = {
  nodes: NODES,
  links: [
    { a: 'ueA', b: 'pcscf' },
    { a: 'pcscf', b: 'scscf' },
    { a: 'scscf', b: 'icscf' },
    { a: 'pcscf', b: 'ueB' },
    { a: 'scscf', b: 'dns' },
    { a: 'icscf', b: 'hss' },
  ],
  mini: { x: 20, y: 130, w: 1840, h: 640 },
};

export const anchors = (from: NodeId, to: NodeId, lane?: 'req' | 'res') => anchorsIn(topology, from, to, lane);
