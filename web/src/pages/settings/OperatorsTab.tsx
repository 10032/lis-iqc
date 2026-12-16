import React, { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { api, type Operator } from '../../api/client';
import { Modal } from '../../components/Modal';
import { useI18n } from '../../i18n';

interface OperatorsTabProps {
  operators: Operator[];
  loadAll: () => Promise<void>;
  onDataChanged: () => void;
}

// 利用浏览器原生 Canvas 缩放签名并透明化浅白底色，确保打印在报告横线上不遮挡线条
async function processSignatureFile(file: File, removeWhiteBg: boolean): Promise<Blob> {
  const bitmap = await createImageBitmap(file);
  try {
    const scale = Math.min(1, 120 / bitmap.height, 360 / bitmap.width);
    const w = Math.max(1, Math.round(bitmap.width * scale));
    const h = Math.max(1, Math.round(bitmap.height * scale));
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d');
    if (!ctx) return file;
    ctx.drawImage(bitmap, 0, 0, w, h);
    if (removeWhiteBg) {
      const img = ctx.getImageData(0, 0, w, h);
      const d = img.data;
      for (let i = 0; i < d.length; i += 4) {
        const r = d[i];
        const g = d[i + 1];
        const b = d[i + 2];
        const max = Math.max(r, g, b);
        const min = Math.min(r, g, b);
        if (min > 200 && max - min < 28) {
          d[i + 3] = 0;
        }
      }
      ctx.putImageData(img, 0, 0);
    }
    return await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('导出签名失败'))), 'image/png');
    });
  } finally {
    bitmap.close();
  }
}

export const OperatorsTab: React.FC<OperatorsTabProps> = ({ operators, loadAll, onDataChanged }) => {
  const { t } = useI18n();
  const qc = useQueryClient();
  const [newOp, setNewOp] = useState({ name: '', role: 'inspector' as 'inspector' | 'reviewer', pin: '' });
  const [sigRev, setSigRev] = useState(1);
  const [removeWhiteBg, setRemoveWhiteBg] = useState(true);
  const [uploadingSig, setUploadingSig] = useState(false);
  const [deletingOp, setDeletingOp] = useState<Operator | null>(null);
  const [editingOp, setEditingOp] = useState<{
    id: number;
    name: string;
    role: 'inspector' | 'reviewer';
    has_pin: boolean;
    has_signature: boolean;
    active: boolean;
    pin: string;
  } | null>(null);

  const { data: pinPolicy } = useQuery({
    queryKey: ['reviewer-pin-policy'],
    queryFn: () => api.getReviewerPinPolicy(),
  });
  const { data: authPolicy } = useQuery({
    queryKey: ['operator-login-policy'],
    queryFn: () => api.authStatus(),
  });

  const activeCount = operators.filter((o) => o.active).length;

  const refreshOperators = async () => {
    await Promise.all([
      loadAll(),
      qc.invalidateQueries({ queryKey: ['operator-login-policy'] }),
    ]);
    onDataChanged();
  };

  const handleUploadSignature = async (opId: number, file?: File) => {
    if (!file) return;
    setUploadingSig(true);
    try {
      const processed = await processSignatureFile(file, removeWhiteBg);
      const fd = new FormData();
      fd.append('file', processed, 'signature.png');
      await api.uploadOperatorSignature(opId, fd);
      setSigRev((v) => v + 1);
      setEditingOp((prev) => (prev && prev.id === opId ? { ...prev, has_signature: true } : prev));
      toast.success('电子签名已保存');
      await refreshOperators();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '上传签名失败');
    } finally {
      setUploadingSig(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs">
        <div>
          <div className="font-semibold text-[#0F172A]">{t('启用工作站全员登录验证（医院服务器部署推荐开启）')}</div>
          <div className="mt-0.5 text-[11px] text-[#667085]">
            开启后，访问本系统需先选择操作员并输入个人 PIN 登录，防止内网非本科室人员误操作并锁定本人签字责任。
          </div>
        </div>
        <label className="flex cursor-pointer items-center gap-2 font-medium text-[#111318]">
          <input
            type="checkbox"
            checked={authPolicy?.require_login ?? true}
            onChange={async (e) => {
              const next = e.target.checked;
              await api.setOperatorLoginPolicy(next);
              await qc.invalidateQueries({ queryKey: ['operator-login-policy'] });
              onDataChanged();
              toast.success(next ? '已开启工作站登录验证' : '已切换为免登录极速模式');
            }}
          />
          {t('启用全员登录')}
        </label>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs">
        <div>
          <div className="font-semibold text-[#0F172A]">{t('失控复核与月报锁月 PIN 强校验（ISO 15189 防冒名签字）')}</div>
          <div className="mt-0.5 text-[11px] text-[#667085]">
            开启后，凡设置了个人 PIN 的审核组长在执行「失控审核确认」或「月报锁定定稿」时，必须输入本人 PIN 方可落款。
          </div>
        </div>
        <label className="flex cursor-pointer items-center gap-2 font-medium text-[#111318]">
          <input
            type="checkbox"
            checked={pinPolicy?.require_reviewer_pin ?? false}
            onChange={async (e) => {
              const next = e.target.checked;
              qc.setQueryData(['reviewer-pin-policy'], { require_reviewer_pin: next });
              await api.setReviewerPinPolicy(next);
              toast.success(next ? '已开启复核/锁月 PIN 强校验' : '已关闭复核/锁月 PIN 强校验');
            }}
          />
          {t('强制校验组长 PIN')}
        </label>
      </div>

      <div className="rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="font-semibold text-[#0F172A]">科室人员名单（用于登录切换、签名打印与月报/失控落款）</div>
          <div className="text-[11px] text-[#667085]">建议离职人员切换为「停用」而非移除，以便历史月报补打仍可代入其电子签名</div>
        </div>

        <div className="mb-4 flex flex-wrap gap-2">
          <input
            type="text"
            placeholder="姓名"
            value={newOp.name}
            onChange={(e) => setNewOp({ ...newOp, name: e.target.value })}
            className="w-32 rounded border border-[#CBD5E1] px-2.5 py-1.5"
          />
          <select
            value={newOp.role}
            onChange={(e) => setNewOp({ ...newOp, role: e.target.value as 'inspector' | 'reviewer' })}
            className="rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
          >
            <option value="inspector">检验员</option>
            <option value="reviewer">审核组长</option>
          </select>
          <input
            type="password"
            placeholder="切换口令(可选)"
            value={newOp.pin}
            onChange={(e) => setNewOp({ ...newOp, pin: e.target.value })}
            className="w-28 rounded border border-[#CBD5E1] px-2.5 py-1.5"
          />
          <button
            type="button"
            onClick={async () => {
              if (!newOp.name.trim()) return;
              await api.createOperator(newOp);
              setNewOp({ name: '', role: 'inspector', pin: '' });
              toast.success('已添加人员');
              await refreshOperators();
            }}
            className="rounded bg-zinc-900 px-3.5 py-1.5 text-white"
          >
            添加人员
          </button>
        </div>

        <div className="flex flex-wrap gap-2">
          {operators.map((op) => {
            const isLastActive = op.active && activeCount <= 1;
            return (
              <div
                key={op.id}
                className={`flex items-center gap-2 rounded border px-3 py-1.5 ${
                  op.active ? 'border-[#E2E8F0] bg-white' : 'border-dashed border-[#CBD5E1] bg-[#F8FAFC] opacity-75'
                }`}
              >
                <span className="font-medium text-[#0F172A]">{op.name}</span>
                <span className="rounded bg-[#F1F5F9] px-1.5 py-0.5 text-[10px] text-[#475469]">
                  {op.role === 'reviewer' ? '审核组长' : '检验员'}
                </span>
                {!op.active && (
                  <span className="rounded bg-[#FEF3C7] px-1.5 py-0.5 text-[10px] text-[#92400E]">已停用</span>
                )}
                {op.has_signature && (
                  <span className="rounded bg-[#ECFDF3] px-1.5 py-0.5 text-[10px] text-[#027A48]">已传签名</span>
                )}
                <button
                  type="button"
                  onClick={() =>
                    setEditingOp({
                      id: op.id,
                      name: op.name,
                      role: op.role,
                      has_pin: op.has_pin,
                      has_signature: Boolean(op.has_signature),
                      active: op.active,
                      pin: '',
                    })
                  }
                  className="rounded border border-[#E2E8F0] bg-[#F8FAFC] px-1.5 py-0.5 text-[11px] text-[#334155] hover:bg-[#F1F5F9]"
                >
                  {op.has_pin ? '🔒 PIN/签名/编辑' : 'PIN/签名/编辑'}
                </button>
                <button
                  type="button"
                  title={isLastActive ? '至少保留一名在职人员，无法移除' : '移除人员'}
                  disabled={isLastActive}
                  onClick={() => setDeletingOp(op)}
                  className={isLastActive ? 'cursor-not-allowed text-[#CBD5E1]' : 'text-[#94A3B8] hover:text-[#DC2626]'}
                >
                  ×
                </button>
              </div>
            );
          })}
        </div>
      </div>

      {/* 编辑人员 / PIN / 电子签名弹窗 */}
      <Modal
        open={Boolean(editingOp)}
        title={editingOp ? `人员配置：${editingOp.name}` : '编辑人员'}
        onClose={() => setEditingOp(null)}
        maxWidthClass="max-w-md"
      >
        {editingOp && (
          <form
            className="space-y-3.5 text-xs"
            onSubmit={async (e) => {
              e.preventDefault();
              if (!editingOp.name.trim()) {
                toast.error('请填写操作人姓名');
                return;
              }
              await api.updateOperator(editingOp.id, {
                name: editingOp.name.trim(),
                role: editingOp.role,
                active: editingOp.active,
                ...(editingOp.pin ? { pin: editingOp.pin } : {}),
              });
              toast.success('已更新人员信息');
              setEditingOp(null);
              await refreshOperators();
            }}
          >
            <div className="grid grid-cols-2 gap-2.5">
              <div>
                <label className="mb-1 block font-medium text-[#334155]">姓名</label>
                <input
                  type="text"
                  value={editingOp.name}
                  onChange={(e) => setEditingOp({ ...editingOp, name: e.target.value })}
                  className="w-full rounded border border-[#CBD5E1] px-2.5 py-1.5"
                />
              </div>
              <div>
                <label className="mb-1 block font-medium text-[#334155]">角色</label>
                <select
                  value={editingOp.role}
                  onChange={(e) => setEditingOp({ ...editingOp, role: e.target.value as 'inspector' | 'reviewer' })}
                  className="w-full rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
                >
                  <option value="inspector">检验员</option>
                  <option value="reviewer">审核组长</option>
                </select>
              </div>
            </div>

            <label className="flex cursor-pointer items-center justify-between rounded border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2">
              <span className="font-medium text-[#334155]">在职状态（停用后不可登录，但保留历史报告签名）</span>
              <input
                type="checkbox"
                checked={editingOp.active}
                disabled={editingOp.active && activeCount <= 1}
                onChange={(e) => setEditingOp({ ...editingOp, active: e.target.checked })}
              />
            </label>

            <div>
              <label className="mb-1 block font-medium text-[#334155]">
                个人 PIN 码{editingOp.has_pin ? '（已设置，留空则保持不变）' : '（当前未设置）'}
              </label>
              <div className="flex gap-2">
                <input
                  type="password"
                  placeholder={editingOp.has_pin ? '输入新 PIN 以覆盖' : '输入个人 PIN 码'}
                  value={editingOp.pin}
                  onChange={(e) => setEditingOp({ ...editingOp, pin: e.target.value })}
                  className="flex-1 rounded border border-[#CBD5E1] px-2.5 py-1.5"
                />
                {editingOp.has_pin && (
                  <button
                    type="button"
                    onClick={async () => {
                      await api.updateOperator(editingOp.id, {
                        name: editingOp.name.trim(),
                        role: editingOp.role,
                        active: editingOp.active,
                        clear_pin: true,
                      });
                      toast.success('已清除该人员 PIN 码');
                      setEditingOp((prev) => (prev ? { ...prev, has_pin: false, pin: '' } : prev));
                      await refreshOperators();
                    }}
                    className="rounded border border-[#FECACA] px-2.5 py-1.5 text-[#DC2626] hover:bg-[#FEF2F2]"
                  >
                    清除 PIN
                  </button>
                )}
              </div>
            </div>

            <div className="rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] p-3">
              <div className="mb-2 flex items-center justify-between">
                <span className="font-medium text-[#334155]">个人手写电子签名（打印月报自动代入）</span>
                <label className="flex cursor-pointer items-center gap-1.5 text-[11px] text-[#475469]">
                  <input
                    type="checkbox"
                    checked={removeWhiteBg}
                    onChange={(e) => setRemoveWhiteBg(e.target.checked)}
                  />
                  自动去白底
                </label>
              </div>
              {editingOp.has_signature ? (
                <div className="mb-2 flex items-center justify-between rounded border border-dashed border-[#CBD5E1] bg-white px-3 py-2">
                  <img
                    src={api.operatorSignatureUrl(editingOp.id, sigRev)}
                    alt={`${editingOp.name}签名`}
                    className="h-9 max-w-[180px] object-contain"
                  />
                  <button
                    type="button"
                    onClick={async () => {
                      await api.deleteOperatorSignature(editingOp.id);
                      setEditingOp((prev) => (prev ? { ...prev, has_signature: false } : prev));
                      toast.success('已清除电子签名');
                      await refreshOperators();
                    }}
                    className="text-[11px] text-[#DC2626] hover:underline"
                  >
                    移除签名
                  </button>
                </div>
              ) : (
                <div className="mb-2 text-[11px] text-[#64748B]">暂未上传签名图片（支持 PNG/JPG/WebP）</div>
              )}
              <label className="inline-flex cursor-pointer items-center gap-1.5 rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5 text-[11px] font-medium text-[#0F172A] hover:bg-[#F1F5F9]">
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  className="hidden"
                  disabled={uploadingSig}
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    e.target.value = '';
                    void handleUploadSignature(editingOp.id, f);
                  }}
                />
                {uploadingSig ? '正在处理并上传…' : editingOp.has_signature ? '更换签名图片' : '上传签名图片'}
              </label>
            </div>

            <div className="flex justify-end gap-2 pt-1">
              <button
                type="button"
                onClick={() => setEditingOp(null)}
                className="rounded border border-[#E2E8F0] px-3 py-1.5 text-[#475469]"
              >
                取消
              </button>
              <button type="submit" className="rounded bg-zinc-900 px-3.5 py-1.5 text-white">
                保存
              </button>
            </div>
          </form>
        )}
      </Modal>

      {/* 移除人员二次确认弹窗 */}
      <Modal
        open={Boolean(deletingOp)}
        title="确认移除人员"
        onClose={() => setDeletingOp(null)}
        maxWidthClass="max-w-sm"
      >
        {deletingOp && (
          <div className="space-y-3 text-xs">
            <p className="leading-relaxed text-[#334155]">
              确定要永久移除「<span className="font-semibold text-[#0F172A]">{deletingOp.name}</span>」吗？
            </p>
            <p className="rounded border border-[#FEF0C7] bg-[#FFFAEB] px-2.5 py-2 text-[11px] text-[#B54708]">
              移除后其电子签名将被一并删除，历史报告补打将无法代入手签。若人员调岗或离职，建议点击「编辑 → 取消勾选在职状态」予以停用。
            </p>
            <div className="flex justify-end gap-2 pt-1">
              <button
                type="button"
                onClick={() => setDeletingOp(null)}
                className="rounded border border-[#E2E8F0] px-3 py-1.5 text-[#475469]"
              >
                取消
              </button>
              <button
                type="button"
                onClick={async () => {
                  try {
                    await api.deleteOperator(deletingOp.id);
                    toast.success('已移除人员');
                    setDeletingOp(null);
                    await refreshOperators();
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : '移除失败');
                  }
                }}
                className="rounded bg-[#DC2626] px-3.5 py-1.5 text-white hover:bg-[#B91C1C]"
              >
                确认移除
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
};
