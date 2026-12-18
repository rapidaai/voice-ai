import React from 'react';
import type { CarbonIconType } from '@carbon/icons-react';
import type { AgentflowNode } from '@/app/pages/assistant/actions/agentflow';

export type NodeIconComponent = CarbonIconType;

export type BaseNodeCardProps = {
  toolbar: React.ReactNode;
  handles: React.ReactNode;
  Icon: NodeIconComponent;
  cardClass: string;
  node: AgentflowNode;
  validationPill: React.ReactNode;
  width: number;
};
