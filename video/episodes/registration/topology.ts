// The five logical functions of the registration example, where each
// sits on the stage, and the links between them.
import { anchors as anchorsIn, type NodeDef, type Topology } from '../../src/map.ts';

const ROW = 560;
export const NODES = {
  ue: { role: '端末', name: 'UE', x: 220, y: ROW, w: 240, h: 190, shape: 'phone' },
  pcscf: { role: '網の窓口', name: 'P-CSCF', x: 680, y: ROW, w: 270, h: 170, shape: 'box' },
  icscf: { role: '担当への案内', name: 'I-CSCF', x: 1120, y: ROW, w: 270, h: 170, shape: 'box' },
  scscf: { role: '登録の担当', name: 'S-CSCF', x: 1580, y: ROW, w: 270, h: 170, shape: 'box' },
  hss: { role: '加入者情報', name: 'HSS', x: 1350, y: 240, w: 300, h: 170, shape: 'db' },
} satisfies Record<string, NodeDef>;
export type NodeId = keyof typeof NODES;

export const topology: Topology = {
  nodes: NODES,
  links: [
    { a: 'ue', b: 'pcscf', protect: true },
    { a: 'pcscf', b: 'icscf' },
    { a: 'icscf', b: 'scscf' },
    { a: 'icscf', b: 'hss' },
    { a: 'scscf', b: 'hss' },
  ],
  mini: { x: 20, y: 150, w: 1840, h: 560 },
};

export const anchors = (from: NodeId, to: NodeId, lane?: 'req' | 'res') => anchorsIn(topology, from, to, lane);
