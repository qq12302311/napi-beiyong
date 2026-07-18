/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import React, { useEffect, useMemo, useState } from 'react';
import {
  Button,
  Card,
  DatePicker,
  Form,
  Input,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { IconRefresh } from '@douyinfe/semi-icons';
import { useTranslation } from 'react-i18next';
import { API, showError, renderQuota, timestamp2string } from '../../helpers';

const { Text, Title } = Typography;

const dayStart = (date) => {
  const d = new Date(date);
  d.setHours(0, 0, 0, 0);
  return Math.floor(d.getTime() / 1000);
};

const dayEnd = (date) => {
  const d = new Date(date);
  d.setHours(23, 59, 59, 999);
  return Math.floor(d.getTime() / 1000);
};

const formatPercent = (value) => `${((Number(value) || 0) * 100).toFixed(1)}%`;
const formatMoney = (value, currency = 'USD') =>
  `${currency || 'USD'} ${(Number(value) || 0).toFixed(2)}`;

const Metric = ({ title, value, extra }) => (
  <Card bodyStyle={{ padding: 14 }}>
    <Text type='tertiary' size='small'>
      {title}
    </Text>
    <div className='mt-2 text-xl font-semibold'>{value}</div>
    {extra ? (
      <div className='mt-1'>
        <Text type='tertiary' size='small'>
          {extra}
        </Text>
      </div>
    ) : null}
  </Card>
);

export default function SubscriptionAnalysis() {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [data, setData] = useState({
    overview: {},
    daily: [],
    users: [],
    plans: [],
  });
  const [filters, setFilters] = useState(() => {
    const start = new Date();
    start.setDate(start.getDate() - 1);
    const end = new Date(start);
    return {
      range: [start, end],
      status: 'active',
      username: '',
    };
  });

  const loadData = async () => {
    const [start, end] = filters.range || [];
    setLoading(true);
    try {
      const res = await API.get('/api/subscription/admin/analysis', {
        params: {
          start_timestamp: dayStart(start || new Date()),
          end_timestamp: dayEnd(end || new Date()),
          status: filters.status,
          username: filters.username,
        },
      });
      const { success, message, data: payload } = res.data;
      if (!success) {
        showError(message);
        return;
      }
      setData(payload || {});
    } catch (error) {
      showError(error.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadData();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const dailyColumns = useMemo(
    () => [
      { title: t('日期'), dataIndex: 'date' },
      {
        title: t('订阅用户用量'),
        dataIndex: 'quota',
        render: (value) => renderQuota(value || 0),
      },
      { title: t('请求数'), dataIndex: 'requests' },
      { title: t('Token 数'), dataIndex: 'token_used' },
      { title: t('活跃订阅'), dataIndex: 'active_subscriptions' },
    ],
    [t],
  );

  const planColumns = useMemo(
    () => [
      { title: t('套餐'), dataIndex: 'plan_title' },
      { title: t('订阅数'), dataIndex: 'subscribers' },
      { title: t('生效中'), dataIndex: 'active_subscribers' },
      {
        title: t('销售额'),
        dataIndex: 'total_revenue',
        render: (value) => formatMoney(value),
      },
      {
        title: t('截至当前已用'),
        dataIndex: 'current_used_quota',
        render: (value) => renderQuota(value || 0),
      },
      {
        title: t('期间用量'),
        dataIndex: 'period_consumed_quota',
        render: (value) => renderQuota(value || 0),
      },
      {
        title: t('平均使用率'),
        dataIndex: 'avg_used_percent',
        render: formatPercent,
      },
    ],
    [t],
  );

  const userColumns = useMemo(
    () => [
      {
        title: t('用户'),
        dataIndex: 'username',
        render: (value, record) => (
          <div>
            <Text strong>{value}</Text>
            {record.display_name ? (
              <div>
                <Text type='tertiary' size='small'>
                  {record.display_name}
                </Text>
              </div>
            ) : null}
          </div>
        ),
      },
      {
        title: t('订阅数'),
        dataIndex: 'subscription_count',
        render: (value, record) => (
          <Space>
            <Tag color='blue' shape='circle'>
              {value || 0}
            </Tag>
            <Text type='tertiary' size='small'>
              {t('生效中')}: {record.active_subscription_count || 0}
            </Text>
          </Space>
        ),
      },
      {
        title: t('整体使用率'),
        dataIndex: 'amount_used',
        render: (value, record) => (
          <div>
            {renderQuota(value || 0)}
            <div>
              <Text type='tertiary' size='small'>
                {formatPercent(record.used_percent)}
              </Text>
            </div>
          </div>
        ),
      },
      {
        title: t('期间总用量'),
        dataIndex: 'period_quota',
        render: (value) => renderQuota(value || 0),
      },
      {
        title: t('日均用量'),
        dataIndex: 'daily_quota',
        render: (value) => renderQuota(value || 0),
      },
      { title: t('期间请求'), dataIndex: 'period_calls' },
      { title: t('分组'), dataIndex: 'group' },
    ],
    [t],
  );

  const subscriptionColumns = useMemo(
    () => [
      { title: t('套餐'), dataIndex: 'plan_title' },
      {
        title: t('状态'),
        dataIndex: 'status',
        render: (value) => (
          <Tag color={value === 'active' ? 'green' : 'grey'}>{value}</Tag>
        ),
      },
      {
        title: t('截至当前已用'),
        dataIndex: 'amount_used',
        render: (value, record) => (
          <div>
            {renderQuota(value || 0)}
            <div>
              <Text type='tertiary' size='small'>
                {formatPercent(record.used_percent)}
              </Text>
            </div>
          </div>
        ),
      },
      {
        title: t('总额度'),
        dataIndex: 'amount_total',
        render: (value) => renderQuota(value || 0),
      },
      {
        title: t('价格'),
        dataIndex: 'price_amount',
        render: (value, record) => formatMoney(value, record.currency),
      },
      {
        title: t('开始时间'),
        dataIndex: 'start_time',
        render: (value) => timestamp2string(value),
      },
      {
        title: t('结束时间'),
        dataIndex: 'end_time',
        render: (value) => timestamp2string(value),
      },
    ],
    [t],
  );

  const overview = data?.overview || {};

  return (
    <div className='mt-[60px] px-2 pb-6'>
      <Spin spinning={loading}>
        <div className='mb-4 flex flex-wrap items-center justify-between gap-3'>
          <div>
            <Title heading={4}>{t('数据分析')}</Title>
            <Text type='tertiary'>
              {t('订阅用户使用情况分析，用于评估套餐定价和额度配置')}
            </Text>
          </div>
          <Button icon={<IconRefresh />} onClick={loadData}>
            {t('刷新')}
          </Button>
        </div>

        <Card bodyStyle={{ padding: 14 }} className='mb-4'>
          <Form layout='horizontal'>
            <Space wrap>
              <DatePicker
                type='dateRange'
                value={filters.range}
                onChange={(value) =>
                  setFilters((prev) => ({ ...prev, range: value }))
                }
              />
              <Select
                value={filters.status}
                style={{ width: 140 }}
                onChange={(value) =>
                  setFilters((prev) => ({ ...prev, status: value }))
                }
                optionList={[
                  { label: t('生效中'), value: 'active' },
                  { label: t('全部'), value: 'all' },
                  { label: t('已取消'), value: 'cancelled' },
                  { label: t('已过期'), value: 'expired' },
                ]}
              />
              <Input
                value={filters.username}
                placeholder={t('用户名/显示名')}
                style={{ width: 180 }}
                showClear
                onChange={(value) =>
                  setFilters((prev) => ({ ...prev, username: value }))
                }
              />
              <Button type='primary' onClick={loadData}>
                {t('查询')}
              </Button>
            </Space>
          </Form>
        </Card>

        <div className='grid grid-cols-1 md:grid-cols-4 gap-3 mb-4'>
          <Metric title={t('订阅用户')} value={overview.subscriptions || 0} />
          <Metric
            title={t('生效中订阅')}
            value={overview.active_subscriptions || 0}
          />
          <Metric
            title={t('期间使用额度')}
            value={renderQuota(overview.period_quota || 0)}
            extra={`${t('请求数')}: ${overview.period_requests || 0}`}
          />
          <Metric
            title={t('截至当前已用额度')}
            value={renderQuota(overview.current_used_quota || 0)}
            extra={`${t('总额度')}: ${renderQuota(overview.total_quota || 0)}`}
          />
        </div>

        <Card title={t('每日使用趋势')} bodyStyle={{ padding: 0 }} className='mb-4'>
          <Table
            size='small'
            columns={dailyColumns}
            dataSource={data.daily || []}
            pagination={{ pageSize: 10 }}
            rowKey='date'
          />
        </Card>

        <Card title={t('套餐汇总')} bodyStyle={{ padding: 0 }} className='mb-4'>
          <Table
            size='small'
            columns={planColumns}
            dataSource={data.plans || []}
            pagination={false}
            rowKey='plan_id'
          />
        </Card>

        <Card title={t('订阅用户明细')} bodyStyle={{ padding: 0 }}>
          <Table
            size='small'
            columns={userColumns}
            dataSource={data.users || []}
            pagination={{ pageSize: 20 }}
            rowKey='user_id'
            expandedRowRender={(record) => (
              <Table
                size='small'
                columns={subscriptionColumns}
                dataSource={record.subscriptions || []}
                pagination={false}
                rowKey='id'
              />
            )}
          />
        </Card>
      </Spin>
    </div>
  );
}
