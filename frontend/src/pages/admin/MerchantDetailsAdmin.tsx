import React, { useState, useEffect } from 'react';
import { useParams, Link } from 'react-router-dom';
import { ArrowLeft, Loader2, Save, Shield, CreditCard, Activity, Snowflake, ToggleLeft, ToggleRight, DollarSign, AlertTriangle, CheckCircle2, Sliders } from 'lucide-react';
import toast from 'react-hot-toast';
import { apiFetch } from '../../lib/api';
import '../merchant/DashboardShared.css';

interface ProviderRouting {
  provider: string;
  name: string;
  enabled: boolean;
  priority: number;
}

interface FeeSchedule {
  feeType: string;
  percentageFee: number;
  fixedFee: number;
  minimumFee: number;
  maximumFee: number;
}

const MerchantDetailsAdmin: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const [merchant, setMerchant] = useState<any>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState('');
  
  // Limits form state
  const [isUpdatingLimits, setIsUpdatingLimits] = useState(false);
  const [limitSuccess, setLimitSuccess] = useState('');
  const [limits, setLimits] = useState({
    currency: 'ETB',
    minAmount: 100,
    maxAmount: 100000
  });

  // Emergency Freeze state
  const [isFreezing, setIsFreezing] = useState(false);

  // Provider Routing Overrides
  const [providers, setProviders] = useState<ProviderRouting[]>([
    { provider: 'TELEBIRR', name: 'Telebirr Mobile Money', enabled: true, priority: 1 },
    { provider: 'CBEBIRR', name: 'Commercial Bank of Ethiopia (CBE Birr)', enabled: true, priority: 2 },
    { provider: 'AWASH', name: 'Awash Bank Birr', enabled: true, priority: 3 },
    { provider: 'BOA', name: 'Bank of Abyssinia', enabled: true, priority: 4 },
    { provider: 'STRIPE', name: 'International Cards (Visa/Mastercard)', enabled: false, priority: 5 },
  ]);
  const [isUpdatingProviders, setIsUpdatingProviders] = useState(false);

  // Custom Fee Schedule
  const [fees, setFees] = useState<FeeSchedule>({
    feeType: 'PERCENTAGE_AND_FIXED',
    percentageFee: 0.018,
    fixedFee: 100,
    minimumFee: 100,
    maximumFee: 50000,
  });
  const [isUpdatingFees, setIsUpdatingFees] = useState(false);

  useEffect(() => {
    const loadMerchantData = async () => {
      try {
        const [merchantData, provData, feeData] = await Promise.all([
          apiFetch(`/api/v1/admin/merchants/${id}`),
          apiFetch(`/api/v1/admin/merchants/${id}/providers`).catch(() => null),
          apiFetch(`/api/v1/admin/merchants/${id}/fees`).catch(() => null),
        ]);
        
        setMerchant(merchantData);
        if (provData && Array.isArray(provData)) {
          setProviders(provData);
        }
        if (feeData && feeData.percentageFee !== undefined) {
          setFees(feeData);
        }
      } catch (err: any) {
        setError(err.message || 'Failed to load merchant details');
      } finally {
        setIsLoading(false);
      }
    };
    loadMerchantData();
  }, [id]);

  const handleUpdateLimits = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsUpdatingLimits(true);
    setLimitSuccess('');
    try {
      await apiFetch(`/api/v1/admin/merchants/${id}/limit`, {
        method: 'PUT',
        body: JSON.stringify({
          currency: limits.currency,
          minAmount: Number(limits.minAmount),
          maxAmount: Number(limits.maxAmount)
        })
      });
      setLimitSuccess('Transaction limits updated successfully');
      toast.success('Transaction limits saved');
      setTimeout(() => setLimitSuccess(''), 3000);
    } catch (err: any) {
      toast.error(err.message || 'Failed to update limits');
    } finally {
      setIsUpdatingLimits(false);
    }
  };

  const handleFreezeToggle = async () => {
    const isCurrentlyFrozen = merchant.status === 'FROZEN' || merchant.status === 'SUSPENDED';
    const actionLabel = isCurrentlyFrozen ? 'Unfreeze Merchant' : 'Emergency Compliance Account Freeze';
    
    if (!window.confirm(`Are you sure you want to execute ${actionLabel} for this merchant? Outbound payouts and card authorizations will be affected immediately.`)) {
      return;
    }

    setIsFreezing(true);
    try {
      if (isCurrentlyFrozen) {
        await apiFetch(`/api/v1/admin/merchants/${id}/approve`, { method: 'PATCH' });
        setMerchant({ ...merchant, status: 'ACTIVE' });
        toast.success('Merchant account unfrozen and returned to ACTIVE status');
      } else {
        await apiFetch(`/api/v1/admin/merchants/${id}/freeze`, {
          method: 'POST',
          body: JSON.stringify({ reason: 'Compliance risk review / Fraud spike detected' }),
        });
        setMerchant({ ...merchant, status: 'FROZEN' });
        toast.error('Merchant frozen. Ledger accounts and outbound payouts halted immediately.');
      }
    } catch (err: any) {
      toast.error(err.message || 'Failed to execute status change');
    } finally {
      setIsFreezing(false);
    }
  };

  const handleToggleProvider = (idx: number) => {
    const updated = [...providers];
    updated[idx].enabled = !updated[idx].enabled;
    setProviders(updated);
  };

  const handleSaveProviders = async () => {
    setIsUpdatingProviders(true);
    try {
      await apiFetch(`/api/v1/admin/merchants/${id}/providers`, {
        method: 'PUT',
        body: JSON.stringify(providers),
      });
      toast.success('Provider routing rules updated successfully');
    } catch (e: any) {
      toast.error('Failed to update provider routing');
    } finally {
      setIsUpdatingProviders(false);
    }
  };

  const handleSaveFees = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsUpdatingFees(true);
    try {
      await apiFetch(`/api/v1/admin/merchants/${id}/fees`, {
        method: 'PUT',
        body: JSON.stringify(fees),
      });
      toast.success('Custom negotiated fee schedule applied');
    } catch (e: any) {
      toast.error('Failed to update fees schedule');
    } finally {
      setIsUpdatingFees(false);
    }
  };

  if (isLoading) {
    return (
      <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '60vh' }}>
        <Loader2 size={32} style={{ color: 'var(--brand-primary)', animation: 'spin 1s linear infinite' }} />
      </div>
    );
  }

  if (error || !merchant) {
    return (
      <div style={{ padding: '2rem', color: '#ef4444', textAlign: 'center' }}>
        <h2>Error Loading Merchant</h2>
        <p>{error}</p>
        <Link to="/admin/merchants" className="dashboard-btn-secondary" style={{ display: 'inline-block', marginTop: '1rem' }}>
          Back to Merchants
        </Link>
      </div>
    );
  }

  const isFrozen = merchant.status === 'FROZEN' || merchant.status === 'SUSPENDED';

  return (
    <div className="font-sans animate-in fade-in duration-300">
      <div className="dashboard-page-header" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '1rem' }}>
          <Link to="/admin/merchants" style={{ color: 'var(--text-secondary)', display: 'flex', alignItems: 'center' }}>
            <ArrowLeft size={20} />
          </Link>
          <div>
            <h1 className="dashboard-page-title" style={{ margin: 0, fontSize: '1.5rem' }}>
              {merchant.legal_name || merchant.legalName || merchant.businessName || 'Merchant Overview'}
            </h1>
            <span style={{ fontSize: '0.8rem', color: 'var(--text-muted)' }}>Tenant ID: {merchant.id}</span>
          </div>
        </div>
        
        <div style={{ display: 'flex', alignItems: 'center', gap: '1rem' }}>
          <span className={`dashboard-status-badge dashboard-status-badge--${
            merchant.status === 'ACTIVE' ? 'success' : isFrozen ? 'failed' : 'pending'
          }`}>
            {merchant.status || 'UNKNOWN'}
          </span>
          
          <button
            onClick={handleFreezeToggle}
            disabled={isFreezing}
            className={`px-4 py-2 rounded-xl text-xs font-bold text-white transition-all shadow-sm flex items-center gap-1.5 ${
              isFrozen
                ? 'bg-emerald-600 hover:bg-emerald-700'
                : 'bg-red-600 hover:bg-red-700 active:scale-95'
            }`}
          >
            {isFreezing ? (
              <Loader2 size={14} className="animate-spin" />
            ) : isFrozen ? (
              <CheckCircle2 size={14} />
            ) : (
              <Snowflake size={14} />
            )}
            {isFrozen ? 'Unfreeze Account' : 'Emergency Freeze'}
          </button>
        </div>
      </div>

      {isFrozen && (
        <div style={{ background: '#fef2f2', border: '1px solid #fecaca', padding: '1rem', borderRadius: '12px', marginTop: '1.5rem', display: 'flex', gap: '1rem', alignItems: 'center' }}>
          <AlertTriangle color="#ef4444" size={24} style={{ flexShrink: 0 }} />
          <div>
            <h4 style={{ margin: 0, fontSize: '0.9rem', color: '#991b1b', fontWeight: 700 }}>Emergency Compliance Hold Active</h4>
            <p style={{ margin: '0.25rem 0 0', fontSize: '0.8rem', color: '#b91c1c' }}>
              Outbound settlements, automated payouts, and customer checkout sessions are currently blocked on the core ledger.
            </p>
          </div>
        </div>
      )}

      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '2rem', marginTop: '2rem' }}>
        {/* Profile Card */}
        <div className="dashboard-card">
          <h2 style={{ fontSize: '1.1rem', marginBottom: '1.5rem', display: 'flex', alignItems: 'center', gap: '0.5rem', fontWeight: 700 }}>
            <Shield size={18} style={{ color: 'var(--brand-primary)' }} />
            Tenant Profile & Compliance
          </h2>
          
          <div className="dashboard-form-group">
            <label>Legal Business Name</label>
            <input type="text" className="dashboard-form-input" value={merchant.legal_name || merchant.legalName || merchant.businessName || 'N/A'} readOnly style={{ background: 'var(--bg-color)', color: 'var(--text-muted)' }} />
          </div>
          <div className="dashboard-form-group">
            <label>Operating Country & Currency</label>
            <input type="text" className="dashboard-form-input" value={`${merchant.country || 'ETH'} — ${merchant.defaultCurrency || 'ETB'}`} readOnly style={{ background: 'var(--bg-color)', color: 'var(--text-muted)' }} />
          </div>
          <div className="dashboard-form-group">
            <label>Compliance Account Status</label>
            <input type="text" className="dashboard-form-input" value={merchant.status || 'UNKNOWN'} readOnly style={{ background: 'var(--bg-color)', color: 'var(--text-muted)' }} />
          </div>
        </div>

        {/* Limits & Compliance */}
        <div className="dashboard-card">
          <h2 style={{ fontSize: '1.1rem', marginBottom: '1.5rem', display: 'flex', alignItems: 'center', gap: '0.5rem', fontWeight: 700 }}>
            <Activity size={18} style={{ color: '#f59e0b' }} />
            Transaction Velocity & Limits
          </h2>
          
          <form onSubmit={handleUpdateLimits}>
            <div className="dashboard-form-group">
              <label>Currency</label>
              <select className="dashboard-form-input" value={limits.currency} onChange={(e) => setLimits({...limits, currency: e.target.value})}>
                <option value="ETB">ETB - Ethiopian Birr</option>
                <option value="USD">USD - US Dollar</option>
              </select>
            </div>
            
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem' }}>
              <div className="dashboard-form-group">
                <label>Min Transaction (ETB)</label>
                <input type="number" className="dashboard-form-input" value={limits.minAmount} onChange={(e) => setLimits({...limits, minAmount: e.target.value as any})} />
              </div>
              <div className="dashboard-form-group">
                <label>Max Single Charge (ETB)</label>
                <input type="number" className="dashboard-form-input" value={limits.maxAmount} onChange={(e) => setLimits({...limits, maxAmount: e.target.value as any})} />
              </div>
            </div>

            {limitSuccess && <div style={{ color: '#10b981', marginBottom: '1rem', fontSize: '0.9rem' }}>{limitSuccess}</div>}

            <button type="submit" className="dashboard-primary-btn" disabled={isUpdatingLimits} style={{ width: '100%', display: 'flex', justifyContent: 'center' }}>
              {isUpdatingLimits ? <Loader2 size={18} className="spin" /> : <><Save size={18} /> Update Limits</>}
            </button>
          </form>
        </div>

        {/* Provider Routing Overrides */}
        <div className="dashboard-card">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1.25rem' }}>
            <h2 style={{ fontSize: '1.1rem', display: 'flex', alignItems: 'center', gap: '0.5rem', fontWeight: 700, margin: 0 }}>
              <Sliders size={18} style={{ color: '#6366f1' }} />
              Provider Routing Overrides
            </h2>
            <button
              onClick={handleSaveProviders}
              disabled={isUpdatingProviders}
              className="dashboard-primary-btn"
              style={{ padding: '0.4rem 0.8rem', fontSize: '0.8rem' }}
            >
              {isUpdatingProviders ? <Loader2 size={14} className="spin" /> : 'Save Routing'}
            </button>
          </div>
          <p style={{ fontSize: '0.8rem', color: 'var(--text-muted)', marginBottom: '1rem' }}>
            Select which payment acquiring channels are authorized for this merchant.
          </p>

          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            {providers.map((p, idx) => (
              <div
                key={p.provider}
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  alignItems: 'center',
                  padding: '0.75rem 1rem',
                  borderRadius: '10px',
                  background: 'var(--bg-color)',
                  border: '1px solid var(--border-subtle)',
                }}
              >
                <div>
                  <div style={{ fontWeight: 600, fontSize: '0.85rem' }}>{p.name}</div>
                  <span style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>Priority: {p.priority}</span>
                </div>
                <button
                  type="button"
                  onClick={() => handleToggleProvider(idx)}
                  style={{ background: 'none', border: 'none', cursor: 'pointer', padding: 0 }}
                >
                  {p.enabled ? (
                    <ToggleRight size={28} color="#10b981" />
                  ) : (
                    <ToggleLeft size={28} color="#94a3b8" />
                  )}
                </button>
              </div>
            ))}
          </div>
        </div>

        {/* Custom Negotiated Fee Schedules */}
        <div className="dashboard-card">
          <h2 style={{ fontSize: '1.1rem', marginBottom: '1.25rem', display: 'flex', alignItems: 'center', gap: '0.5rem', fontWeight: 700 }}>
            <DollarSign size={18} style={{ color: '#10b981' }} />
            Negotiated Contract Fee Schedule
          </h2>
          <p style={{ fontSize: '0.8rem', color: 'var(--text-muted)', marginBottom: '1rem' }}>
            Override default platform fee (2.5% + 2.00 ETB) with tailored rates for this enterprise tenant.
          </p>

          <form onSubmit={handleSaveFees}>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem' }}>
              <div className="dashboard-form-group">
                <label>Percentage Rate (%)</label>
                <input
                  type="number"
                  step="0.001"
                  className="dashboard-form-input"
                  value={fees.percentageFee * 100}
                  onChange={(e) => setFees({ ...fees, percentageFee: parseFloat(e.target.value) / 100 })}
                />
              </div>
              <div className="dashboard-form-group">
                <label>Fixed Fee (Cents)</label>
                <input
                  type="number"
                  className="dashboard-form-input"
                  value={fees.fixedFee}
                  onChange={(e) => setFees({ ...fees, fixedFee: parseInt(e.target.value) })}
                />
              </div>
            </div>

            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem' }}>
              <div className="dashboard-form-group">
                <label>Minimum Fee (Cents)</label>
                <input
                  type="number"
                  className="dashboard-form-input"
                  value={fees.minimumFee}
                  onChange={(e) => setFees({ ...fees, minimumFee: parseInt(e.target.value) })}
                />
              </div>
              <div className="dashboard-form-group">
                <label>Maximum Fee Cap (Cents)</label>
                <input
                  type="number"
                  className="dashboard-form-input"
                  value={fees.maximumFee}
                  onChange={(e) => setFees({ ...fees, maximumFee: parseInt(e.target.value) })}
                />
              </div>
            </div>

            <button type="submit" className="dashboard-primary-btn" disabled={isUpdatingFees} style={{ width: '100%', display: 'flex', justifyContent: 'center', marginTop: '0.5rem' }}>
              {isUpdatingFees ? <Loader2 size={18} className="spin" /> : <><Save size={18} /> Save Fee Schedule</>}
            </button>
          </form>
        </div>
      </div>
    </div>
  );
};

export default MerchantDetailsAdmin;
