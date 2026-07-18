/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/

import React, { useEffect, useMemo, useState } from "react";
import {
  Checkbox,
  Empty,
  Input,
  InputNumber,
  Modal,
  Spin,
  Tag,
  Typography,
} from "@douyinfe/semi-ui";
import { IconSearch } from "@douyinfe/semi-icons";
import { API, showError, showSuccess } from "../../../../helpers";

const { Text } = Typography;

function formatTs(ts) {
  if (!ts) return "-";
  return new Date(ts * 1000).toLocaleString();
}

const BatchExtendSubscriptionsModal = ({ visible, onCancel, onSuccess, t }) => {
  const [loading, setLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [rows, setRows] = useState([]);
  const [selectedIds, setSelectedIds] = useState([]);
  const [days, setDays] = useState(1);
  const [keyword, setKeyword] = useState("");

  const groups = useMemo(() => {
    const map = new Map();
    rows.forEach((row) => {
      if (!map.has(row.user_id)) {
        map.set(row.user_id, {
          userId: row.user_id,
          username: row.username,
          displayName: row.display_name,
          subscriptions: [],
        });
      }
      map.get(row.user_id).subscriptions.push(row);
    });
    return Array.from(map.values());
  }, [rows]);

  const filteredGroups = useMemo(() => {
    const value = keyword.trim().toLowerCase();
    if (!value) return groups;
    return groups.filter((group) => {
      const userMatch = [group.userId, group.username, group.displayName]
        .join(" ")
        .toLowerCase()
        .includes(value);
      return (
        userMatch ||
        group.subscriptions.some((sub) =>
          [sub.id, sub.plan_id, sub.plan_title]
            .join(" ")
            .toLowerCase()
            .includes(value),
        )
      );
    });
  }, [groups, keyword]);

  const allIds = useMemo(() => rows.map((row) => row.id), [rows]);
  const allSelected =
    allIds.length > 0 && allIds.every((id) => selectedIds.includes(id));
  const selectedUserCount = useMemo(() => {
    const userIds = new Set(
      rows
        .filter((row) => selectedIds.includes(row.id))
        .map((row) => row.user_id),
    );
    return userIds.size;
  }, [rows, selectedIds]);

  const loadRows = async () => {
    setLoading(true);
    try {
      const res = await API.get(
        "/api/subscription/admin/active_user_subscriptions",
      );
      if (res.data?.success) {
        setRows(res.data.data || []);
      } else {
        showError(res.data?.message || t("加载失败"));
      }
    } catch (error) {
      showError(t("请求失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!visible) return;
    setSelectedIds([]);
    setDays(1);
    setKeyword("");
    loadRows();
  }, [visible]);

  const setSubscriptionChecked = (id, checked) => {
    setSelectedIds((current) =>
      checked
        ? Array.from(new Set([...current, id]))
        : current.filter((item) => item !== id),
    );
  };

  const setUserChecked = (subscriptions, checked) => {
    const ids = subscriptions.map((sub) => sub.id);
    setSelectedIds((current) =>
      checked
        ? Array.from(new Set([...current, ...ids]))
        : current.filter((id) => !ids.includes(id)),
    );
  };

  const submit = () => {
    const parsedDays = Number(days);
    if (!Number.isInteger(parsedDays) || parsedDays < 1 || parsedDays > 36500) {
      showError(t("请输入 1 至 36500 之间的整数天数"));
      return;
    }
    if (selectedIds.length === 0) {
      showError(t("请至少选择一个生效订阅"));
      return;
    }

    Modal.confirm({
      title: t("确认批量延长订阅"),
      content: t(
        `将为 ${selectedUserCount} 个用户的 ${selectedIds.length} 个生效订阅延长 ${parsedDays} 天，到期时间将在当前值上累加。是否继续？`,
      ),
      centered: true,
      onOk: async () => {
        setSubmitting(true);
        try {
          const res = await API.post(
            "/api/subscription/admin/active_user_subscriptions/extend",
            { subscription_ids: selectedIds, days: parsedDays },
          );
          if (res.data?.success) {
            showSuccess(
              t(
                `已延长 ${selectedUserCount} 个用户的 ${selectedIds.length} 个订阅`,
              ),
            );
            onCancel();
            onSuccess?.();
          } else {
            showError(res.data?.message || t("操作失败"));
          }
        } catch (error) {
          showError(t("请求失败"));
        } finally {
          setSubmitting(false);
        }
      },
    });
  };

  return (
    <Modal
      title={t("批量延长生效订阅")}
      visible={visible}
      width={900}
      centered
      okText={t("批量延长")}
      cancelText={t("取消")}
      confirmLoading={submitting}
      onOk={submit}
      onCancel={onCancel}
      bodyStyle={{ maxHeight: "68vh", overflow: "hidden" }}
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-col md:flex-row gap-2 md:items-center">
          <Input
            prefix={<IconSearch />}
            value={keyword}
            onChange={setKeyword}
            placeholder={t("搜索用户、套餐或订阅 ID")}
            showClear
            className="flex-1"
          />
          <InputNumber
            value={days}
            min={1}
            max={36500}
            step={1}
            precision={0}
            suffix={t("天")}
            onChange={setDays}
            style={{ width: 180 }}
          />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <Checkbox
            checked={allSelected}
            indeterminate={selectedIds.length > 0 && !allSelected}
            disabled={allIds.length === 0}
            onChange={(event) =>
              setSelectedIds(event.target.checked ? allIds : [])
            }
          >
            {t("全选全部生效订阅")}
          </Checkbox>
          <Text type="tertiary">
            {t(
              `共 ${groups.length} 个用户、${rows.length} 个生效订阅；已选择 ${selectedUserCount} 个用户、${selectedIds.length} 个订阅`,
            )}
          </Text>
        </div>

        <div
          className="overflow-y-auto border-t border-solid pt-2"
          style={{ maxHeight: "48vh", borderColor: "var(--semi-color-border)" }}
        >
          {loading ? (
            <div className="flex justify-center p-8">
              <Spin size="large" />
            </div>
          ) : filteredGroups.length === 0 ? (
            <Empty description={t("暂无生效订阅")} />
          ) : (
            <div className="flex flex-col divide-y">
              {filteredGroups.map((group) => {
                const ids = group.subscriptions.map((sub) => sub.id);
                const selectedCount = ids.filter((id) =>
                  selectedIds.includes(id),
                ).length;
                return (
                  <div key={group.userId} className="py-3">
                    <div className="flex items-center gap-2 mb-2">
                      <Checkbox
                        checked={selectedCount === ids.length}
                        indeterminate={
                          selectedCount > 0 && selectedCount < ids.length
                        }
                        onChange={(event) =>
                          setUserChecked(
                            group.subscriptions,
                            event.target.checked,
                          )
                        }
                      />
                      <Text strong>{group.username || "-"}</Text>
                      {group.displayName &&
                        group.displayName !== group.username && (
                          <Text type="tertiary">{group.displayName}</Text>
                        )}
                      <Tag size="small">ID: {group.userId}</Tag>
                      <Text type="tertiary">
                        {selectedCount}/{ids.length}
                      </Text>
                    </div>
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-2 pl-6">
                      {group.subscriptions.map((sub) => (
                        <label
                          key={sub.id}
                          className="flex items-start gap-2 cursor-pointer"
                        >
                          <Checkbox
                            checked={selectedIds.includes(sub.id)}
                            onChange={(event) =>
                              setSubscriptionChecked(
                                sub.id,
                                event.target.checked,
                              )
                            }
                          />
                          <span className="min-w-0">
                            <span className="block truncate">
                              {sub.plan_title || `#${sub.plan_id}`}
                            </span>
                            <Text type="tertiary" size="small">
                              #{sub.id} · {t("到期")}: {formatTs(sub.end_time)}
                            </Text>
                          </span>
                        </label>
                      ))}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </Modal>
  );
};

export default BatchExtendSubscriptionsModal;
