import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Button,
  Card,
  Empty,
  Input,
  Skeleton,
  Space,
  Tag,
  Tooltip,
  Typography,
} from '@douyinfe/semi-ui';
import { IllustrationNoResult } from '@douyinfe/semi-illustrations';
import {
  IconAlertTriangle,
  IconPulse,
  IconRefresh,
  IconSearch,
} from '@douyinfe/semi-icons';
import { useTranslation } from 'react-i18next';
import { API, showError } from '../../helpers';

const { Text, Title } = Typography;

const REFRESH_SECONDS = 10;
const MAX_HISTORY_POINTS = 60;

const statusMeta = {
  operational: {
    label: '正常',
    badge: 'OPERATIONAL',
    color: '#16a34a',
    bg: 'rgba(22, 163, 74, 0.12)',
  },
  degraded: {
    label: '降级',
    badge: 'DEGRADED',
    color: '#d97706',
    bg: 'rgba(217, 119, 6, 0.14)',
  },
  outage: {
    label: '异常',
    badge: 'OUTAGE',
    color: '#dc2626',
    bg: 'rgba(220, 38, 38, 0.13)',
  },
};

const kumaStatusMeta = {
  1: { label: '正常', color: '#16a34a', bg: 'rgba(22, 163, 74, 0.12)' },
  0: { label: '异常', color: '#dc2626', bg: 'rgba(220, 38, 38, 0.13)' },
  2: { label: '高延迟', color: '#d97706', bg: 'rgba(217, 119, 6, 0.14)' },
  3: { label: '维护中', color: '#2563eb', bg: 'rgba(37, 99, 235, 0.12)' },
};

const formatUptime = (value) => {
  const percent = Number(value || 0) * 100;
  if (!Number.isFinite(percent) || percent <= 0) return '--';
  return `${percent.toFixed(2)}%`;
};

const formatMs = (value) => {
  const ms = Number(value || 0);
  if (!Number.isFinite(ms) || ms <= 0) return '--';
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)}s`;
  return `${Math.round(ms)}ms`;
};

const formatHeartbeatTime = (value) => {
  if (!value) return '--';
  const normalized = `${String(value).replace(' ', 'T')}Z`;
  const date = new Date(normalized);
  if (Number.isNaN(date.getTime())) return String(value);
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  const hours = String(date.getHours()).padStart(2, '0');
  const minutes = String(date.getMinutes()).padStart(2, '0');
  const seconds = String(date.getSeconds()).padStart(2, '0');
  return `${month}-${day} ${hours}:${minutes}:${seconds}`;
};

const getHeartbeatTimestamp = (heartbeat) => {
  if (!heartbeat?.time) return 0;
  const normalized = `${String(heartbeat.time).replace(' ', 'T')}Z`;
  const timestamp = new Date(normalized).getTime();
  return Number.isNaN(timestamp) ? 0 : timestamp;
};

const getMonitorHeartbeats = (monitor) => {
  const heartbeats = Array.isArray(monitor.heartbeats) ? monitor.heartbeats : [];
  return [...heartbeats]
    .filter((item) => item?.time)
    .sort((a, b) => getHeartbeatTimestamp(a) - getHeartbeatTimestamp(b))
    .slice(-MAX_HISTORY_POINTS);
};

const getMonitorStatus = (monitor) => {
  const latestHeartbeat = getLatestHeartbeat(monitor);
  const status = latestHeartbeat?.status ?? monitor.status;
  if (status === 0) return 'outage';
  if (status === 2 || status === 3) return 'degraded';
  return 'operational';
};

const getLatestHeartbeat = (monitor) => {
  const heartbeats = getMonitorHeartbeats(monitor);
  return heartbeats[heartbeats.length - 1] || null;
};

const getGroupStatus = (monitors = []) => {
  if (monitors.some((monitor) => getMonitorStatus(monitor) === 'outage')) {
    return 'outage';
  }
  if (monitors.some((monitor) => getMonitorStatus(monitor) === 'degraded')) {
    return 'degraded';
  }
  return 'operational';
};

const Metric = ({ label, value, sub }) => (
  <div className='rounded-lg border border-slate-200 bg-white/70 px-3 py-2'>
    <div className='text-xs font-medium text-slate-500'>{label}</div>
    <div className='mt-1 text-xl font-semibold leading-tight text-slate-950'>
      {value}
    </div>
    {sub ? <div className='mt-1 text-xs text-slate-500'>{sub}</div> : null}
  </div>
);

const MonitorBars = ({ monitor }) => {
  const bars = useMemo(() => {
    const history = getMonitorHeartbeats(monitor);
    const placeholders = Array.from(
      { length: Math.max(0, MAX_HISTORY_POINTS - history.length) },
      () => ({ sampled: false }),
    );
    return [
      ...placeholders,
      ...history.map((item) => ({
        ...item,
        sampled: true,
      })),
    ];
  }, [monitor.heartbeats]);
  const sampledBars = useMemo(() => bars.filter((point) => point.sampled), [bars]);
  const firstSample = sampledBars[0];
  const lastSample = sampledBars[sampledBars.length - 1];

  return (
    <>
      <div className='flex h-12 items-end gap-[3px]'>
        {bars.map((point, index) => {
          const meta = kumaStatusMeta[point.status] || kumaStatusMeta[0];
          const tooltipContent = point.sampled
            ? `${monitor.name} · ${formatHeartbeatTime(point.time)} · ${meta.label} · 延迟 ${formatMs(point.ping)}`
            : '未检测';
          return (
          <Tooltip
            key={`${monitor.name}-${point.time || 'empty'}-${index}`}
            content={tooltipContent}
          >
            <div
              className='min-w-[4px] flex-1 rounded-[2px] transition-transform hover:scale-y-110'
              title={tooltipContent}
              aria-label={tooltipContent}
              style={{
                height: point.sampled ? 34 : 18,
                background: point.sampled ? meta.color : '#e5e7eb',
                opacity: point.sampled ? 1 : 0.75,
              }}
            />
          </Tooltip>
          );
        })}
      </div>
      <div className='mt-2 flex items-center justify-between text-xs text-slate-400'>
        <span>{firstSample?.time ? formatHeartbeatTime(firstSample.time) : '近 60 分钟'}</span>
        <span>{lastSample?.time ? formatHeartbeatTime(lastSample.time) : '现在'}</span>
      </div>
    </>
  );
};

const MonitorCard = ({ monitor, categoryName }) => {
  const cardStatus = getMonitorStatus(monitor);
  const meta = statusMeta[cardStatus] || statusMeta.degraded;
  const kumaMeta = kumaStatusMeta[monitor.status] || kumaStatusMeta[0];
  const latestHeartbeat = getLatestHeartbeat(monitor);
  const currentStatus = latestHeartbeat?.status ?? monitor.status;
  const testSuccess = currentStatus === 1 ? 1 : 0;

  return (
    <Card
      shadows='hover'
      className='!rounded-lg border border-slate-200/80 bg-white/90'
      bodyStyle={{ padding: 18 }}
    >
      <div className='flex items-start justify-between gap-4'>
        <div className='min-w-0'>
          <div className='flex flex-wrap items-center gap-2'>
            <h3 className='m-0 truncate text-lg font-semibold text-slate-950'>
              {monitor.name}
            </h3>
            <span className='rounded-full border border-slate-200 bg-slate-50 px-2 py-0.5 text-xs font-medium text-slate-600'>
              {categoryName}
            </span>
          </div>
          <div className='mt-1 truncate text-sm text-slate-500'>
            {monitor.group || '默认分组'}
          </div>
        </div>
        <span
          className='shrink-0 rounded-full px-3 py-1 text-xs font-semibold'
          style={{ color: meta.color, background: meta.bg }}
        >
          {meta.label}
        </span>
      </div>

      <div className='mt-5 grid grid-cols-2 gap-3'>
        <Metric label='对话延迟' value={formatMs(latestHeartbeat?.ping)} />
        <Metric label='端点 PING' value={formatMs(latestHeartbeat?.ping)} />
      </div>

      <div className='mt-5 flex items-end justify-between gap-4'>
        <div>
          <div className='text-xs font-medium text-slate-500'>UPTIME</div>
          <div className='mt-1 text-2xl font-semibold text-slate-950'>
            {formatUptime(monitor.uptime)}
          </div>
        </div>
        <div className='text-right text-xs text-slate-500'>
          <div>渠道 1/1</div>
          <div className='mt-1'>测试 {testSuccess}/1</div>
          <div className='mt-1'>模型 1</div>
        </div>
      </div>

      <div className='mt-5'>
        <MonitorBars monitor={monitor} />
      </div>

      <div className='mt-5 flex flex-wrap gap-2'>
        <Tag color='white'>{monitor.group || '默认分组'}</Tag>
        <Tag color='white'>近 60 分钟状态</Tag>
      </div>
    </Card>
  );
};

const GroupStatus2 = () => {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [uptimeData, setUptimeData] = useState([]);
  const [keyword, setKeyword] = useState('');
  const [countdown, setCountdown] = useState(REFRESH_SECONDS);

  const fetchUptimeStatus = useCallback(async (silent = false) => {
    if (silent) {
      setRefreshing(true);
    } else {
      setLoading(true);
    }
    try {
      const res = await API.get('/api/uptime/status');
      const { success, message, data } = res.data;
      if (!success) {
        setUptimeData([]);
        showError(message || t('加载服务可用性失败'));
        return;
      }
      setUptimeData(Array.isArray(data) ? data : []);
      setCountdown(REFRESH_SECONDS);
    } catch (error) {
      showError(error?.message || t('加载服务可用性失败'));
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [t]);

  useEffect(() => {
    fetchUptimeStatus(false);
  }, [fetchUptimeStatus]);

  useEffect(() => {
    const timer = window.setInterval(() => {
      setCountdown((value) => {
        if (value <= 1) {
          fetchUptimeStatus(true);
          return REFRESH_SECONDS;
        }
        return value - 1;
      });
    }, 1000);
    return () => window.clearInterval(timer);
  }, [fetchUptimeStatus]);

  const monitors = useMemo(
    () =>
      uptimeData.flatMap((group) =>
        (group.monitors || []).map((monitor) => ({
          ...monitor,
          categoryName: group.categoryName || '默认分类',
        })),
      ),
    [uptimeData],
  );

  const filteredMonitors = useMemo(() => {
    const normalizedKeyword = keyword.trim().toLowerCase();
    if (!normalizedKeyword) return monitors;
    return monitors.filter((monitor) =>
      [monitor.name, monitor.group, monitor.categoryName]
        .join(' ')
        .toLowerCase()
        .includes(normalizedKeyword),
    );
  }, [keyword, monitors]);

  const overallStatus = useMemo(() => getGroupStatus(monitors), [monitors]);

  const summary = useMemo(() => {
    const total = monitors.length;
    const operational = monitors.filter(
      (monitor) => getMonitorStatus(monitor) === 'operational',
    ).length;
    const avgValues = monitors
      .map((monitor) => Number(monitor.uptime || 0))
      .filter((value) => value > 0);
    const avgUptime =
      avgValues.length > 0
        ? avgValues.reduce((sum, value) => sum + value, 0) / avgValues.length
        : 0;
    return { total, operational, avgUptime };
  }, [monitors]);

  const topMeta = statusMeta[overallStatus];

  return (
    <div className='min-h-screen bg-[linear-gradient(135deg,#f8fafc_0%,#eef6f1_42%,#f5f0e8_100%)] px-4 pb-12 pt-[88px] md:px-8'>
      <div className='mx-auto max-w-7xl'>
        <div className='flex flex-col gap-5 md:flex-row md:items-end md:justify-between'>
          <div>
            <div className='mb-3 inline-flex items-center gap-2 rounded-full border border-white/70 bg-white/70 px-3 py-1 text-xs font-medium text-slate-600 shadow-sm'>
              <IconPulse />
              Service Monitor
            </div>
            <Title heading={2} style={{ margin: 0 }}>
              {t('分组监控2')}
            </Title>
            <Text type='secondary'>
              {t('按分组监控页面风格展示系统服务可用性状态')}
            </Text>
          </div>

          <div className='flex flex-wrap items-center gap-2'>
            <span
              className='inline-flex items-center gap-2 rounded-full px-3 py-1.5 text-xs font-semibold'
              style={{ color: topMeta.color, background: topMeta.bg }}
            >
              {overallStatus !== 'operational' ? <IconAlertTriangle /> : null}
              {topMeta.badge}
            </span>
            <Button
              icon={<IconRefresh />}
              loading={refreshing}
              onClick={() => fetchUptimeStatus(true)}
            />
            <span className='text-xs text-slate-500'>
              {countdown}s 后刷新
            </span>
          </div>
        </div>

        <div className='mt-6 grid grid-cols-1 gap-3 md:grid-cols-3'>
          <Metric label='监控服务' value={summary.total} />
          <Metric
            label='正常服务'
            value={`${summary.operational}/${summary.total}`}
          />
          <Metric label='平均可用率' value={formatUptime(summary.avgUptime)} />
        </div>

        <div className='mt-6 flex flex-col gap-3 md:flex-row md:items-center md:justify-between'>
          <Input
            showClear
            prefix={<IconSearch />}
            value={keyword}
            onChange={setKeyword}
            placeholder={t('搜索服务 / 分组 / 分类')}
            style={{ maxWidth: 360 }}
          />
          <Space className='text-xs text-slate-500'>
            {Object.entries(kumaStatusMeta).map(([status, meta]) => (
              <span key={status} className='inline-flex items-center gap-1'>
                <span
                  className='h-2.5 w-2.5 rounded-full'
                  style={{ background: meta.color }}
                />
                {meta.label}
              </span>
            ))}
          </Space>
        </div>

        {loading ? (
          <div className='mt-6 grid grid-cols-1 gap-4 lg:grid-cols-2 xl:grid-cols-3'>
            {[0, 1, 2, 3, 4, 5].map((item) => (
              <Card key={item} className='!rounded-lg'>
                <Skeleton
                  placeholder={
                    <Skeleton.Paragraph rows={8} style={{ width: '100%' }} />
                  }
                  loading
                />
              </Card>
            ))}
          </div>
        ) : filteredMonitors.length === 0 ? (
          <div className='mt-12 flex justify-center'>
            <Empty
              image={<IllustrationNoResult style={{ width: 150, height: 150 }} />}
              title={t('没有找到服务可用性数据')}
              description={t('可以尝试更换关键词，或在系统设置中配置 Uptime。')}
            />
          </div>
        ) : (
          <div className='mt-6 grid grid-cols-1 gap-4 lg:grid-cols-2 xl:grid-cols-3'>
            {filteredMonitors.map((monitor) => (
              <MonitorCard
                key={`${monitor.categoryName}-${monitor.group}-${monitor.name}`}
                monitor={monitor}
                categoryName={monitor.categoryName}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  );
};

export default GroupStatus2;
