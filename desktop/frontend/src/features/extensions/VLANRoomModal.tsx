import { useState, type FormEvent } from 'react';
import { Network as NetworkIcon, Pencil, Plus } from 'lucide-react';
import type { Network, SaveVLANRoomInput, VLANRoom } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { FormField } from '../../components/FormField';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';
import { validateVLANRoomDraft, vlanRoomDraft, type VLANRoomDraft } from '../../lib/vlan';

export interface VLANRoomModalProps {
  network: Network;
  rooms: VLANRoom[];
  maxRooms: number;
  /** 传入表示编辑已有房间；省略表示新建。 */
  room?: VLANRoom;
  onClose: () => void;
  onSaved?: (network: Network) => void;
}

/** 新建/编辑虚拟局域网房间：名称、IPv4 子网 CIDR、自动分配池与可选静态范围（与后端/服务端同规则预检）。 */
export function VLANRoomModal({ network, rooms, maxRooms, room, onClose, onSaved }: VLANRoomModalProps) {
  const { bridge, refresh, toast } = useApp();
  const editing = room !== undefined;
  const [draft, setDraft] = useState<VLANRoomDraft>(() => vlanRoomDraft(room));
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const update = (key: keyof VLANRoomDraft, value: string) => {
    setDraft((prev) => ({ ...prev, [key]: value }));
    if (formError) setFormError(null);
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    const validation = validateVLANRoomDraft(draft, rooms, room?.roomId, maxRooms);
    if (validation) {
      setFormError(validation);
      return;
    }
    setFormError(null);
    setBusy(true);
    try {
      const input: SaveVLANRoomInput = {
        networkId: network.id,
        ...(room ? { roomId: room.roomId } : {}),
        name: draft.name,
        subnet: draft.subnet,
        poolStart: draft.poolStart,
        poolEnd: draft.poolEnd,
        ...(draft.staticStart ? { staticStart: draft.staticStart, staticEnd: draft.staticEnd } : {}),
      };
      const updated = room ? await bridge.updateVLANRoom(input) : await bridge.createVLANRoom(input);
      await refresh();
      toast('success', editing ? `已保存房间「${draft.name}」的配置` : `已创建房间「${draft.name}」`);
      onSaved?.(updated);
      onClose();
    } catch (err) {
      setFormError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title={editing ? `编辑房间「${room.name}」` : '新建房间'}
      subtitle={editing ? '修改后，不再符合新规划的租约会被释放。' : '设置房间名称、IPv4 子网与地址池。'}
      icon={editing ? <Pencil size={20} /> : <NetworkIcon size={20} />}
      tone="sakura"
      size="md"
      onClose={() => {
        if (!busy) onClose();
      }}
      busy={busy}
      onSubmit={(event) => void handleSubmit(event)}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button type="submit" variant="primary" icon={editing ? <Pencil size={15} /> : <Plus size={16} />} loading={busy}>
            {editing ? '保存修改' : '创建房间'}
          </Button>
        </>
      }
    >
      <div className="form-grid">
        <FormField label="房间名称" htmlFor="vlan-room-name" hint="最多 96 字节（约 32 个汉字），同网络内不可重名。">
          <input
            id="vlan-room-name"
            className="input"
            value={draft.name}
            maxLength={96}
            autoComplete="off"
            placeholder="例如：周末主房间"
            data-autofocus
            onChange={(event) => update('name', event.target.value)}
          />
        </FormField>

        <FormField label="子网（CIDR）" htmlFor="vlan-room-subnet" hint="RFC1918 私网 IPv4 网络地址，前缀长度 /16–/29，例如 10.42.0.0/24。">
          <input
            id="vlan-room-subnet"
            className="input input--mono"
            value={draft.subnet}
            autoComplete="off"
            spellCheck={false}
            placeholder="10.42.0.0/24"
            onChange={(event) => update('subnet', event.target.value)}
          />
        </FormField>

        <div className="form-grid form-grid--2">
          <FormField label="自动分配池起始" htmlFor="vlan-room-pool-start" hint="在可用主机范围内。">
            <input
              id="vlan-room-pool-start"
              className="input input--mono"
              value={draft.poolStart}
              autoComplete="off"
              spellCheck={false}
              placeholder="10.42.0.10"
              onChange={(event) => update('poolStart', event.target.value)}
            />
          </FormField>
          <FormField label="自动分配池结束" htmlFor="vlan-room-pool-end" hint="须不早于起始地址。">
            <input
              id="vlan-room-pool-end"
              className="input input--mono"
              value={draft.poolEnd}
              autoComplete="off"
              spellCheck={false}
              placeholder="10.42.0.20"
              onChange={(event) => update('poolEnd', event.target.value)}
            />
          </FormField>
        </div>

        <div className="form-grid form-grid--2">
          <FormField label="静态范围起始" htmlFor="vlan-room-static-start" optional hint="与结束项同时填写或同时留空。">
            <input
              id="vlan-room-static-start"
              className="input input--mono"
              value={draft.staticStart}
              autoComplete="off"
              spellCheck={false}
              placeholder="10.42.0.100"
              onChange={(event) => update('staticStart', event.target.value)}
            />
          </FormField>
          <FormField label="静态范围结束" htmlFor="vlan-room-static-end" optional hint="不得与自动分配池重叠。">
            <input
              id="vlan-room-static-end"
              className="input input--mono"
              value={draft.staticEnd}
              autoComplete="off"
              spellCheck={false}
              placeholder="10.42.0.110"
              onChange={(event) => update('staticEnd', event.target.value)}
            />
          </FormField>
        </div>

        {formError ? (
          <div className="form-error-summary" role="alert" data-testid="vlan-room-error">
            <p>{formError}</p>
          </div>
        ) : null}
      </div>
    </Modal>
  );
}
