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

import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Button,
  Card,
  Collapse,
  Col,
  Divider,
  Form,
  Input,
  InputNumber,
  Row,
  Radio,
  Space,
  Spin,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import {
  compareObjects,
  API,
  showError,
  showSuccess,
  showWarning,
  verifyJSON,
} from '../../../helpers';
import { useTranslation } from 'react-i18next';

const { Text } = Typography;

const safeParse = (value, fallback) => {
  if (typeof value !== 'string' || value.trim() === '') {
    return fallback;
  }
  try {
    return JSON.parse(value);
  } catch (error) {
    return fallback;
  }
};

const formatJSON = (value) => JSON.stringify(value, null, 2);

const parseGroupRows = (groupRatioValue, usableGroupsValue) => {
  const groupRatio = safeParse(groupRatioValue, {});
  const usableGroups = safeParse(usableGroupsValue, {});
  const groupNames = Array.from(
    new Set([
      ...Object.keys(groupRatio || {}),
      ...Object.keys(usableGroups || {}),
    ]),
  ).sort();

  return groupNames.map((group) => ({
    key: `${group}-${Math.random().toString(36).slice(2, 8)}`,
    group,
    ratio:
      typeof groupRatio[group] === 'number'
        ? groupRatio[group]
        : Number(groupRatio[group]) || 1,
    description:
      typeof usableGroups[group] === 'string' ? usableGroups[group] : '',
  }));
};

const serializeGroupRows = (rows) => {
  const groupRatio = {};
  const userUsableGroups = {};

  rows.forEach((row) => {
    const group = row.group?.trim();
    if (!group) return;

    const ratio = Number(row.ratio);
    groupRatio[group] = Number.isFinite(ratio) ? ratio : 1;
    userUsableGroups[group] = row.description?.trim() || group;
  });

  return {
    GroupRatio: formatJSON(groupRatio),
    UserUsableGroups: formatJSON(userUsableGroups),
  };
};

const parseSpecialRatioRows = (value) => {
  const parsed = safeParse(value, {});
  const rows = [];

  Object.entries(parsed || {}).forEach(([userGroup, mapping]) => {
    if (!mapping || typeof mapping !== 'object' || Array.isArray(mapping)) {
      return;
    }
    Object.entries(mapping).forEach(([targetGroup, ratio]) => {
      rows.push({
        key: `${userGroup}-${targetGroup}-${Math.random().toString(36).slice(2, 8)}`,
        userGroup,
        targetGroup,
        ratio: typeof ratio === 'number' ? ratio : Number(ratio) || 1,
      });
    });
  });

  return rows;
};

const serializeSpecialRatioRows = (rows) => {
  const result = {};

  rows.forEach((row) => {
    const userGroup = row.userGroup?.trim();
    const targetGroup = row.targetGroup?.trim();
    if (!userGroup || !targetGroup) return;

    if (!result[userGroup]) {
      result[userGroup] = {};
    }
    const ratio = Number(row.ratio);
    result[userGroup][targetGroup] = Number.isFinite(ratio) ? ratio : 1;
  });

  return formatJSON(result);
};

const parseSpecialUsableRows = (value) => {
  const parsed = safeParse(value, {});
  const rows = [];

  Object.entries(parsed || {}).forEach(([userGroup, mapping]) => {
    if (!mapping || typeof mapping !== 'object' || Array.isArray(mapping)) {
      return;
    }
    Object.entries(mapping).forEach(([operationKey, description]) => {
      let operation = 'add';
      let targetGroup = operationKey;

      if (operationKey.startsWith('-:')) {
        operation = 'remove';
        targetGroup = operationKey.slice(2);
      } else if (operationKey.startsWith('+:')) {
        targetGroup = operationKey.slice(2);
      }

      rows.push({
        key: `${userGroup}-${operationKey}-${Math.random().toString(36).slice(2, 8)}`,
        userGroup,
        operation,
        targetGroup,
        description: typeof description === 'string' ? description : '',
      });
    });
  });

  return rows;
};

const serializeSpecialUsableRows = (rows) => {
  const result = {};

  rows.forEach((row) => {
    const userGroup = row.userGroup?.trim();
    const targetGroup = row.targetGroup?.trim();
    if (!userGroup || !targetGroup) return;

    if (!result[userGroup]) {
      result[userGroup] = {};
    }
    const key =
      row.operation === 'remove' ? `-:${targetGroup}` : `+:${targetGroup}`;
    result[userGroup][key] = row.description?.trim() || targetGroup;
  });

  return formatJSON(result);
};

const parseAutoGroupRows = (value) => {
  const parsed = safeParse(value, []);
  if (!Array.isArray(parsed)) {
    return [];
  }
  return parsed.map((group, index) => ({
    key: `${group}-${index}-${Math.random().toString(36).slice(2, 8)}`,
    group: typeof group === 'string' ? group : '',
  }));
};

const parseDisabledGroupRows = (value) => {
  const parsed = safeParse(value, []);
  if (!Array.isArray(parsed)) {
    return [];
  }
  return parsed.map((group, index) => ({
    key: `${group}-${index}-${Math.random().toString(36).slice(2, 8)}`,
    group: typeof group === 'string' ? group : '',
  }));
};

const serializeAutoGroupRows = (rows) =>
  formatJSON(
    rows
      .map((row) => row.group?.trim())
      .filter((group) => typeof group === 'string' && group !== ''),
  );

const serializeDisabledGroupRows = (rows) =>
  formatJSON(
    rows
      .map((row) => row.group?.trim())
      .filter((group) => typeof group === 'string' && group !== ''),
  );

const emptyGroupRow = () => ({
  key: `group-${Math.random().toString(36).slice(2, 8)}`,
  group: '',
  ratio: 1,
  description: '',
});

const emptySpecialRatioRow = () => ({
  key: `special-ratio-${Math.random().toString(36).slice(2, 8)}`,
  userGroup: '',
  targetGroup: '',
  ratio: 1,
});

const emptySpecialUsableRow = () => ({
  key: `special-usable-${Math.random().toString(36).slice(2, 8)}`,
  userGroup: '',
  operation: 'add',
  targetGroup: '',
  description: '',
});

const emptyAutoGroupRow = () => ({
  key: `auto-group-${Math.random().toString(36).slice(2, 8)}`,
  group: '',
});

const emptyDisabledGroupRow = () => ({
  key: `disabled-group-${Math.random().toString(36).slice(2, 8)}`,
  group: '',
});

const VisualSection = ({ title, extra, children }) => (
  <Card
    shadows='hover'
    className='!rounded-2xl'
    bodyStyle={{ padding: 16 }}
    style={{ marginBottom: 16 }}
  >
    <div className='mb-3 flex flex-wrap items-center justify-between gap-3'>
      <div>
        <Text strong>{title}</Text>
        {extra ? (
          <div className='mt-1'>
            <Text type='tertiary' size='small'>
              {extra}
            </Text>
          </div>
        ) : null}
      </div>
    </div>
    {children}
  </Card>
);

export default function GroupRatioSettings(props) {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [inputs, setInputs] = useState({
    GroupRatio: '',
    UserUsableGroups: '',
    GroupGroupRatio: '',
    'group_ratio_setting.group_special_usable_group': '',
    AutoGroups: '',
    DisabledGroups: '',
    DefaultUseAutoGroup: false,
  });
  const [groupRows, setGroupRows] = useState([]);
  const [specialRatioRows, setSpecialRatioRows] = useState([]);
  const [specialUsableRows, setSpecialUsableRows] = useState([]);
  const [autoGroupRows, setAutoGroupRows] = useState([]);
  const [disabledGroupRows, setDisabledGroupRows] = useState([]);
  const [editMode, setEditMode] = useState('visual');
  const refForm = useRef();
  const [inputsRow, setInputsRow] = useState(inputs);

  const syncFormValues = (patch) => {
    if (refForm.current) {
      refForm.current.setValues({ ...inputs, ...patch });
    }
  };

  const updateInputs = (patch) => {
    setInputs((prev) => {
      const next = { ...prev, ...patch };
      syncFormValues(next);
      return next;
    });
  };

  const applyGroupRows = (rows) => {
    setGroupRows(rows);
    updateInputs(serializeGroupRows(rows));
  };

  const applySpecialRatioRows = (rows) => {
    setSpecialRatioRows(rows);
    updateInputs({ GroupGroupRatio: serializeSpecialRatioRows(rows) });
  };

  const applySpecialUsableRows = (rows) => {
    setSpecialUsableRows(rows);
    updateInputs({
      'group_ratio_setting.group_special_usable_group':
        serializeSpecialUsableRows(rows),
    });
  };

  const applyAutoGroupRows = (rows) => {
    setAutoGroupRows(rows);
    updateInputs({ AutoGroups: serializeAutoGroupRows(rows) });
  };

  const applyDisabledGroupRows = (rows) => {
    setDisabledGroupRows(rows);
    updateInputs({ DisabledGroups: serializeDisabledGroupRows(rows) });
  };

  async function onSubmit() {
    try {
      await refForm.current
        .validate()
        .then(() => {
          const updateArray = compareObjects(inputs, inputsRow);
          if (!updateArray.length) {
            return showWarning(t('你似乎并没有修改什么'));
          }

          const requestQueue = updateArray.map((item) => {
            const value =
              typeof inputs[item.key] === 'boolean'
                ? String(inputs[item.key])
                : inputs[item.key];
            return API.put('/api/option/', { key: item.key, value });
          });

          setLoading(true);
          Promise.all(requestQueue)
            .then((res) => {
              if (res.includes(undefined)) {
                return showError(
                  requestQueue.length > 1
                    ? t('部分保存失败，请重试')
                    : t('保存失败'),
                );
              }

              for (let i = 0; i < res.length; i++) {
                if (!res[i].data.success) {
                  return showError(res[i].data.message);
                }
              }

              showSuccess(t('保存成功'));
              props.refresh();
            })
            .catch((error) => {
              console.error('Unexpected error:', error);
              showError(t('保存失败，请重试'));
            })
            .finally(() => {
              setLoading(false);
            });
        })
        .catch(() => {
          showError(t('请检查输入'));
        });
    } catch (error) {
      showError(t('请检查输入'));
      console.error(error);
    }
  }

  useEffect(() => {
    const currentInputs = {};
    for (let key in props.options) {
      if (Object.keys(inputs).includes(key)) {
        currentInputs[key] = props.options[key];
      }
    }

    const nextInputs = { ...inputs, ...currentInputs };
    setInputs(nextInputs);
    setInputsRow(structuredClone(nextInputs));
    setGroupRows(
      parseGroupRows(nextInputs.GroupRatio, nextInputs.UserUsableGroups),
    );
    setSpecialRatioRows(parseSpecialRatioRows(nextInputs.GroupGroupRatio));
    setSpecialUsableRows(
      parseSpecialUsableRows(
        nextInputs['group_ratio_setting.group_special_usable_group'],
      ),
    );
    setAutoGroupRows(parseAutoGroupRows(nextInputs.AutoGroups));
    setDisabledGroupRows(parseDisabledGroupRows(nextInputs.DisabledGroups));
    refForm.current?.setValues(nextInputs);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.options]);

  const knownGroups = useMemo(() => {
    const groups = groupRows
      .map((row) => row.group?.trim())
      .filter((group) => group);
    return Array.from(new Set(groups)).sort();
  }, [groupRows]);

  return (
    <Spin spinning={loading}>
      <div className='mb-4 flex flex-wrap items-center gap-2'>
        <Radio.Group
          type='button'
          buttonSize='small'
          value={editMode}
          onChange={(event) => setEditMode(event.target.value)}
        >
          <Radio value='visual'>{t('可视化编辑')}</Radio>
          <Radio value='json'>{t('JSON 编辑')}</Radio>
        </Radio.Group>
        <Text type='tertiary'>
          {editMode === 'visual'
            ? t('分组相关设置') + ' JSON ' + t('会随着下面的操作自动同步。')
            : t('直接编辑原始 JSON，适合批量修改复杂配置。')}
        </Text>
      </div>

      {editMode === 'visual' ? (
        <>
      <VisualSection
        title={t('分组倍率')}
        extra={t(
          '在这里统一维护分组名称、倍率和默认展示描述，适合替代手写 GroupRatio / UserUsableGroups JSON。',
        )}
      >
        <Space wrap style={{ marginBottom: 12 }}>
          {knownGroups.length > 0 ? (
            knownGroups.map((group) => (
              <Tag key={group} color='cyan'>
                {group}
              </Tag>
            ))
          ) : (
            <Text type='tertiary'>{t('暂无数据，点击下方按钮添加键值对')}</Text>
          )}
        </Space>
        <div className='flex flex-col gap-3'>
          {groupRows.map((row, index) => (
            <Card key={row.key} bodyStyle={{ padding: 12 }}>
              <Row gutter={12} align='middle'>
                <Col xs={24} md={7}>
                  <Input
                    value={row.group}
                    placeholder={t('请输入分组名称')}
                    onChange={(value) => {
                      const next = [...groupRows];
                      next[index] = { ...row, group: value };
                      applyGroupRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={5}>
                  <InputNumber
                    value={row.ratio}
                    min={0}
                    step={0.1}
                    style={{ width: '100%' }}
                    placeholder={t('倍率')}
                    onChange={(value) => {
                      const next = [...groupRows];
                      next[index] = { ...row, ratio: value ?? 1 };
                      applyGroupRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={8}>
                  <Input
                    value={row.description}
                    placeholder={t('描述')}
                    onChange={(value) => {
                      const next = [...groupRows];
                      next[index] = { ...row, description: value };
                      applyGroupRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={4}>
                  <Button
                    type='danger'
                    theme='borderless'
                    onClick={() =>
                      applyGroupRows(
                        groupRows.filter((item) => item.key !== row.key),
                      )
                    }
                  >
                    {t('删除')}
                  </Button>
                </Col>
              </Row>
            </Card>
          ))}
        </div>
        <Button
          style={{ marginTop: 12 }}
          onClick={() => applyGroupRows([...groupRows, emptyGroupRow()])}
        >
          {t('添加分组')}
        </Button>
      </VisualSection>

      <VisualSection
        title={t('分组特殊倍率')}
        extra={t(
          '为某个用户分组指定访问目标分组时的专属倍率，例如 vip 用户使用 default 分组时单独计费。',
        )}
      >
        <div className='flex flex-col gap-3'>
          {specialRatioRows.map((row, index) => (
            <Card key={row.key} bodyStyle={{ padding: 12 }}>
              <Row gutter={12} align='middle'>
                <Col xs={24} md={7}>
                  <Input
                    value={row.userGroup}
                    placeholder={t('用户分组')}
                    onChange={(value) => {
                      const next = [...specialRatioRows];
                      next[index] = { ...row, userGroup: value };
                      applySpecialRatioRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={7}>
                  <Input
                    value={row.targetGroup}
                    placeholder={t('选择分组')}
                    onChange={(value) => {
                      const next = [...specialRatioRows];
                      next[index] = { ...row, targetGroup: value };
                      applySpecialRatioRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={6}>
                  <InputNumber
                    value={row.ratio}
                    min={0}
                    step={0.1}
                    style={{ width: '100%' }}
                    placeholder={t('倍率')}
                    onChange={(value) => {
                      const next = [...specialRatioRows];
                      next[index] = { ...row, ratio: value ?? 1 };
                      applySpecialRatioRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={4}>
                  <Button
                    type='danger'
                    theme='borderless'
                    onClick={() =>
                      applySpecialRatioRows(
                        specialRatioRows.filter((item) => item.key !== row.key),
                      )
                    }
                  >
                    {t('删除')}
                  </Button>
                </Col>
              </Row>
            </Card>
          ))}
        </div>
        <Button
          style={{ marginTop: 12 }}
          onClick={() =>
            applySpecialRatioRows([...specialRatioRows, emptySpecialRatioRow()])
          }
        >
          {t('添加')}
        </Button>
      </VisualSection>

      <VisualSection
        title={t('分组特殊可用分组')}
        extra={t(
          '给用户分组追加或移除特定可用分组，适合做差异化授权；删除操作会写成 -:group，添加操作会写成 +:group。',
        )}
      >
        <div className='flex flex-col gap-3'>
          {specialUsableRows.map((row, index) => (
            <Card key={row.key} bodyStyle={{ padding: 12 }}>
              <Row gutter={12} align='middle'>
                <Col xs={24} md={6}>
                  <Input
                    value={row.userGroup}
                    placeholder={t('用户分组')}
                    onChange={(value) => {
                      const next = [...specialUsableRows];
                      next[index] = { ...row, userGroup: value };
                      applySpecialUsableRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={5}>
                  <Input
                    value={row.operation === 'remove' ? t('删除') : t('添加')}
                    readOnly
                    onClick={() => {
                      const next = [...specialUsableRows];
                      next[index] = {
                        ...row,
                        operation:
                          row.operation === 'remove' ? 'add' : 'remove',
                      };
                      applySpecialUsableRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={5}>
                  <Input
                    value={row.targetGroup}
                    placeholder={t('分组')}
                    onChange={(value) => {
                      const next = [...specialUsableRows];
                      next[index] = { ...row, targetGroup: value };
                      applySpecialUsableRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={4}>
                  <Input
                    value={row.description}
                    placeholder={t('描述')}
                    onChange={(value) => {
                      const next = [...specialUsableRows];
                      next[index] = { ...row, description: value };
                      applySpecialUsableRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={4}>
                  <Button
                    type='danger'
                    theme='borderless'
                    onClick={() =>
                      applySpecialUsableRows(
                        specialUsableRows.filter(
                          (item) => item.key !== row.key,
                        ),
                      )
                    }
                  >
                    {t('删除')}
                  </Button>
                </Col>
              </Row>
            </Card>
          ))}
        </div>
        <Button
          style={{ marginTop: 12 }}
          onClick={() =>
            applySpecialUsableRows([
              ...specialUsableRows,
              emptySpecialUsableRow(),
            ])
          }
        >
          {t('添加')}
        </Button>
      </VisualSection>

      <VisualSection
        title={t('自动分组auto，从第一个开始选择')}
        extra={t('这里按顺序维护 auto 分组链路，系统会从上到下依次尝试。')}
      >
        <div className='flex flex-col gap-3'>
          {autoGroupRows.map((row, index) => (
            <Card key={row.key} bodyStyle={{ padding: 12 }}>
              <Row gutter={12} align='middle'>
                <Col xs={24} md={16}>
                  <Input
                    value={row.group}
                    placeholder={t('请输入分组名称')}
                    onChange={(value) => {
                      const next = [...autoGroupRows];
                      next[index] = { ...row, group: value };
                      applyAutoGroupRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={4}>
                  <Button
                    theme='borderless'
                    disabled={index === 0}
                    onClick={() => {
                      if (index === 0) return;
                      const next = [...autoGroupRows];
                      [next[index - 1], next[index]] = [
                        next[index],
                        next[index - 1],
                      ];
                      applyAutoGroupRows(next);
                    }}
                  >
                    {t('上移')}
                  </Button>
                </Col>
                <Col xs={24} md={4}>
                  <Button
                    type='danger'
                    theme='borderless'
                    onClick={() =>
                      applyAutoGroupRows(
                        autoGroupRows.filter((item) => item.key !== row.key),
                      )
                    }
                  >
                    {t('删除')}
                  </Button>
                </Col>
              </Row>
            </Card>
          ))}
        </div>
        <Button
          style={{ marginTop: 12 }}
          onClick={() =>
            applyAutoGroupRows([...autoGroupRows, emptyAutoGroupRow()])
          }
        >
          {t('添加分组')}
        </Button>
      </VisualSection>

      <VisualSection
        title={t('禁用分组')}
        extra={t(
          '临时禁用故障分组后，客户新建令牌、切换令牌分组、Playground 选择和 auto 兜底都会跳过这些分组。',
        )}
      >
        <Space wrap style={{ marginBottom: 12 }}>
          {disabledGroupRows
            .map((row) => row.group?.trim())
            .filter((group) => group)
            .map((group) => (
              <Tag key={group} color='red'>
                {group}
              </Tag>
            ))}
          {disabledGroupRows.every((row) => !row.group?.trim()) ? (
            <Text type='tertiary'>{t('暂无禁用分组')}</Text>
          ) : null}
        </Space>
        <div className='flex flex-col gap-3'>
          {disabledGroupRows.map((row, index) => (
            <Card key={row.key} bodyStyle={{ padding: 12 }}>
              <Row gutter={12} align='middle'>
                <Col xs={24} md={16}>
                  <Input
                    value={row.group}
                    placeholder={t('请输入分组名称')}
                    onChange={(value) => {
                      const next = [...disabledGroupRows];
                      next[index] = { ...row, group: value };
                      applyDisabledGroupRows(next);
                    }}
                  />
                </Col>
                <Col xs={24} md={4}>
                  <Button
                    type='danger'
                    theme='borderless'
                    onClick={() =>
                      applyDisabledGroupRows(
                        disabledGroupRows.filter(
                          (item) => item.key !== row.key,
                        ),
                      )
                    }
                  >
                    {t('删除')}
                  </Button>
                </Col>
              </Row>
            </Card>
          ))}
        </div>
        <Button
          style={{ marginTop: 12 }}
          onClick={() =>
            applyDisabledGroupRows([
              ...disabledGroupRows,
              emptyDisabledGroupRow(),
            ])
          }
        >
          {t('添加禁用分组')}
        </Button>
      </VisualSection>

        </>
      ) : null}

      <Card
        shadows='hover'
        className='!rounded-2xl'
        bodyStyle={{ padding: 16 }}
      >
        <Form
          values={inputs}
          getFormApi={(formAPI) => (refForm.current = formAPI)}
          style={{ marginBottom: 0 }}
        >
          <Row gutter={16}>
            <Col span={24}>
              <Form.Switch
                label={t(
                  '创建令牌默认选择auto分组，初始令牌也将设为auto（否则留空，为用户默认分组）',
                )}
                field={'DefaultUseAutoGroup'}
                onChange={(value) =>
                  updateInputs({ DefaultUseAutoGroup: value })
                }
              />
            </Col>
          </Row>

          {editMode === 'visual' ? <Divider margin='16px' /> : null}

          <Collapse
            key={editMode}
            keepDOM
            defaultActiveKey={editMode === 'json' ? ['advanced-group-json'] : []}
          >
            <Collapse.Panel
              header={editMode === 'json' ? t('JSON 编辑') : t('高级选项')}
              itemKey='advanced-group-json'
            >
              <Text type='tertiary'>
                {t(
                  '原始 JSON 会和上方可视化编辑保持同步，适合处理复杂或批量修改。',
                )}
              </Text>
              <div className='mt-4' />
              <Row gutter={16}>
                <Col xs={24} sm={16}>
                  <Form.TextArea
                    label={t('分组倍率')}
                    placeholder={t('为一个 JSON 文本，键为分组名称，值为倍率')}
                    extraText={t(
                      '分组倍率设置，可以在此处新增分组或修改现有分组的倍率，格式为 JSON 字符串，例如：{"vip": 0.5, "test": 1}，表示 vip 分组的倍率为 0.5，test 分组的倍率为 1',
                    )}
                    field={'GroupRatio'}
                    autosize={{ minRows: 6, maxRows: 12 }}
                    trigger='blur'
                    stopValidateWithError
                    rules={[
                      {
                        validator: (rule, value) => verifyJSON(value),
                        message: t('不是合法的 JSON 字符串'),
                      },
                    ]}
                    onChange={(value) => {
                      updateInputs({ GroupRatio: value });
                      if (
                        verifyJSON(value) &&
                        verifyJSON(inputs.UserUsableGroups)
                      ) {
                        setGroupRows(
                          parseGroupRows(value, inputs.UserUsableGroups),
                        );
                      }
                    }}
                  />
                </Col>
              </Row>
              <Row gutter={16}>
                <Col xs={24} sm={16}>
                  <Form.TextArea
                    label={t('用户可选分组')}
                    placeholder={t(
                      '为一个 JSON 文本，键为分组名称，值为分组描述',
                    )}
                    extraText={t(
                      '用户新建令牌时可选的分组，格式为 JSON 字符串，例如：{"vip": "VIP 用户", "test": "测试"}，表示用户可以选择 vip 分组和 test 分组',
                    )}
                    field={'UserUsableGroups'}
                    autosize={{ minRows: 6, maxRows: 12 }}
                    trigger='blur'
                    stopValidateWithError
                    rules={[
                      {
                        validator: (rule, value) => verifyJSON(value),
                        message: t('不是合法的 JSON 字符串'),
                      },
                    ]}
                    onChange={(value) => {
                      updateInputs({ UserUsableGroups: value });
                      if (verifyJSON(inputs.GroupRatio) && verifyJSON(value)) {
                        setGroupRows(parseGroupRows(inputs.GroupRatio, value));
                      }
                    }}
                  />
                </Col>
              </Row>
              <Row gutter={16}>
                <Col xs={24} sm={16}>
                  <Form.TextArea
                    label={t('分组特殊倍率')}
                    placeholder={t('为一个 JSON 文本')}
                    extraText={t(
                      '键为分组名称，值为另一个 JSON 对象，键为分组名称，值为该分组的用户的特殊分组倍率，例如：{"vip": {"default": 0.5, "test": 1}}，表示 vip 分组的用户在使用default分组的令牌时倍率为0.5，使用test分组时倍率为1',
                    )}
                    field={'GroupGroupRatio'}
                    autosize={{ minRows: 6, maxRows: 12 }}
                    trigger='blur'
                    stopValidateWithError
                    rules={[
                      {
                        validator: (rule, value) => verifyJSON(value),
                        message: t('不是合法的 JSON 字符串'),
                      },
                    ]}
                    onChange={(value) => {
                      updateInputs({ GroupGroupRatio: value });
                      if (verifyJSON(value)) {
                        setSpecialRatioRows(parseSpecialRatioRows(value));
                      }
                    }}
                  />
                </Col>
              </Row>
              <Row gutter={16}>
                <Col xs={24} sm={16}>
                  <Form.TextArea
                    label={t('分组特殊可用分组')}
                    placeholder={t('为一个 JSON 文本')}
                    extraText={t(
                      '键为用户分组名称，值为操作映射对象。内层键以"+:"开头表示添加指定分组（键值为分组名称，值为描述），以"-:"开头表示移除指定分组（键值为分组名称），不带前缀的键直接添加该分组。例如：{"vip": {"+:premium": "高级分组", "special": "特殊分组", "-:default": "默认分组"}}，表示 vip 分组的用户可以使用 premium 和 special 分组，同时移除 default 分组的访问权限',
                    )}
                    field={'group_ratio_setting.group_special_usable_group'}
                    autosize={{ minRows: 6, maxRows: 12 }}
                    trigger='blur'
                    stopValidateWithError
                    rules={[
                      {
                        validator: (rule, value) => verifyJSON(value),
                        message: t('不是合法的 JSON 字符串'),
                      },
                    ]}
                    onChange={(value) => {
                      updateInputs({
                        'group_ratio_setting.group_special_usable_group': value,
                      });
                      if (verifyJSON(value)) {
                        setSpecialUsableRows(parseSpecialUsableRows(value));
                      }
                    }}
                  />
                </Col>
              </Row>
              <Row gutter={16}>
                <Col xs={24} sm={16}>
                  <Form.TextArea
                    label={t('自动分组auto，从第一个开始选择')}
                    placeholder={t('为一个 JSON 文本')}
                    field={'AutoGroups'}
                    autosize={{ minRows: 4, maxRows: 12 }}
                    trigger='blur'
                    stopValidateWithError
                    rules={[
                      {
                        validator: (rule, value) => {
                          if (!value || value.trim() === '') {
                            return true;
                          }

                          try {
                            const parsed = JSON.parse(value);
                            return (
                              Array.isArray(parsed) &&
                              parsed.every((item) => typeof item === 'string')
                            );
                          } catch (error) {
                            return false;
                          }
                        },
                        message: t(
                          '必须是有效的 JSON 字符串数组，例如：["g1","g2"]',
                        ),
                      },
                    ]}
                    onChange={(value) => {
                      updateInputs({ AutoGroups: value });
                      try {
                        const parsed = JSON.parse(value);
                        if (Array.isArray(parsed)) {
                          setAutoGroupRows(parseAutoGroupRows(value));
                        }
                      } catch (error) {
                        // ignore invalid JSON until validation
                      }
                    }}
                  />
                </Col>
              </Row>
              <Row gutter={16}>
                <Col xs={24} sm={16}>
                  <Form.TextArea
                    label={t('禁用分组')}
                    placeholder={t('为一个 JSON 文本')}
                    extraText={t(
                      '禁用分组列表，格式为 JSON 字符串数组，例如：["g1","g2"]。禁用后客户不能选择这些分组，auto 和跨分组重试也会跳过。',
                    )}
                    field={'DisabledGroups'}
                    autosize={{ minRows: 4, maxRows: 12 }}
                    trigger='blur'
                    stopValidateWithError
                    rules={[
                      {
                        validator: (rule, value) => {
                          if (!value || value.trim() === '') {
                            return true;
                          }

                          try {
                            const parsed = JSON.parse(value);
                            return (
                              Array.isArray(parsed) &&
                              parsed.every((item) => typeof item === 'string')
                            );
                          } catch (error) {
                            return false;
                          }
                        },
                        message: t(
                          '必须是有效的 JSON 字符串数组，例如：["g1","g2"]',
                        ),
                      },
                    ]}
                    onChange={(value) => {
                      updateInputs({ DisabledGroups: value });
                      try {
                        const parsed = JSON.parse(value);
                        if (Array.isArray(parsed)) {
                          setDisabledGroupRows(parseDisabledGroupRows(value));
                        }
                      } catch (error) {
                        // ignore invalid JSON until validation
                      }
                    }}
                  />
                </Col>
              </Row>
            </Collapse.Panel>
          </Collapse>
        </Form>
      </Card>

      <Button style={{ marginTop: 16 }} onClick={onSubmit}>
        {t('保存分组相关设置')}
      </Button>
    </Spin>
  );
}
