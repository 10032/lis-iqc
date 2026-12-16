import React from 'react';
import type { Instrument, LotBatchDetail, PanelPreset, QCLot, RuleConfig, Section, TEaPreset, TestItem } from '../../api/client';
import { InstrumentPanelModals } from './InstrumentPanelModals';
import { ItemConfigModal } from './ItemConfigModal';
import { LotConfigModals } from './LotConfigModals';
export interface SettingsModalsProps {
  sections: Section[];
  instruments: Instrument[];
  teaPresets: TEaPreset[];
  panels: PanelPreset[];
  selectedPanelId: string;
  setSelectedPanelId: (id: string) => void;
  checkedPanelCodes: string[];
  setCheckedPanelCodes: React.Dispatch<React.SetStateAction<string[]>>;
  panelModalOpen: boolean;
  setPanelModalOpen: (v: boolean) => void;
  handleApplyPanel: () => Promise<void>;

  instModalOpen: boolean;
  setInstModalOpen: (v: boolean) => void;
  newInst: { section_id: number; name: string; model: string; serial_no: string };
  setNewInst: React.Dispatch<React.SetStateAction<{ section_id: number; name: string; model: string; serial_no: string }>>;
  setSelectedInstId: (id: number) => void;

  cloneModalOpen: boolean;
  setCloneModalOpen: (v: boolean) => void;
  cloneTargetInst: Instrument | null;
  cloneForm: { name: string; include_lots: boolean };
  setCloneForm: React.Dispatch<React.SetStateAction<{ name: string; include_lots: boolean }>>;

  batchReplaceOpen: boolean;
  setBatchReplaceOpen: (v: boolean) => void;
  activeLotGroups: { lot_no: string; count: number }[];
  oldLotNoSelected: string;
  setOldLotNoSelected: (v: string) => void;
  batchLotRows: LotBatchDetail[];
  setBatchLotRows: React.Dispatch<React.SetStateAction<LotBatchDetail[]>>;
  batchNewLotNo: string;
  setBatchNewLotNo: (v: string) => void;
  batchNewExpiry: string;
  setBatchNewExpiry: (v: string) => void;
  handleCommitBatchReplace: () => Promise<void>;

  itemModalOpen: boolean;
  setItemModalOpen: (v: boolean) => void;
  editingItem: Partial<TestItem> & { qualText?: string; semiText?: string };
  setEditingItem: React.Dispatch<React.SetStateAction<Partial<TestItem> & { qualText?: string; semiText?: string }>>;
  initLotsEnabled: boolean;
  setInitLotsEnabled: (v: boolean) => void;
  initLots: { level_name: string; lot_no: string; target_mean: number; target_sd: number; expected_value: string; expiry_date: string }[];
  setInitLots: React.Dispatch<React.SetStateAction<{ level_name: string; lot_no: string; target_mean: number; target_sd: number; expected_value: string; expiry_date: string }[]>>;
  handleApplyRulesAll: () => Promise<void>;
  handleSaveItem: () => Promise<void>;

  lotModalOpen: boolean;
  setLotModalOpen: (v: boolean) => void;
  editingLot: Partial<QCLot>;
  setEditingLot: React.Dispatch<React.SetStateAction<Partial<QCLot>>>;
  currentLotItem: TestItem | undefined;
  handleSaveLot: () => Promise<void>;

  setConfigMsg: (msg: string) => void;
  loadAll: () => Promise<void>;
  onDataChanged: () => void;
  ruleList: { key: keyof RuleConfig; label: string; desc: string }[];
  defaultRules: RuleConfig;
}


export const SettingsModals: React.FC<SettingsModalsProps> = (props) => (
  <>
    <InstrumentPanelModals {...props} />
    <ItemConfigModal {...props} />
    <LotConfigModals {...props} />
  </>
);
