import React, { useState } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { useDispatch, useSelector } from 'react-redux';
import { Shield, Store, Globe, LogOut, ChevronUp, ChevronDown, Sparkles } from 'lucide-react';
import { setCredentials, logout } from '../../store/slices/authSlice';
import type { RootState } from '../../store/store';

export const DevRoleSwitcher: React.FC = () => {
  const [isOpen, setIsOpen] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();
  const dispatch = useDispatch();
  const { user, isAuthenticated } = useSelector((state: RootState) => state.auth);

  const switchRole = (role: 'MERCHANT_OWNER' | 'SUPER_ADMIN' | 'PUBLIC') => {
    if (role === 'SUPER_ADMIN') {
      dispatch(
        setCredentials({
          user: {
            id: 'admin_demo_001',
            email: 'admin@easypay.et',
            role: 'SUPER_ADMIN',
            name: 'Platform Super Administrator',
          },
          accessToken: 'demo_super_admin_jwt_token',
        })
      );
      if (!location.pathname.startsWith('/admin')) {
        navigate('/admin');
      }
    } else if (role === 'MERCHANT_OWNER') {
      dispatch(
        setCredentials({
          user: {
            id: 'merch_user_001',
            email: 'merchant@easypay.et',
            role: 'MERCHANT_OWNER',
            merchantId: 'merch_demo_12345',
            name: 'Demo Merchant Owner',
          },
          accessToken: 'demo_merchant_owner_jwt_token',
        })
      );
      if (!location.pathname.startsWith('/dashboard')) {
        navigate('/dashboard');
      }
    } else {
      dispatch(logout());
      navigate('/');
    }
    setIsOpen(false);
  };

  return (
    <div className="fixed bottom-4 left-4 z-50 font-sans">
      <div className="relative">
        {isOpen && (
          <div className="absolute bottom-12 left-0 mb-2 w-72 bg-slate-900/95 text-slate-100 rounded-xl shadow-2xl border border-slate-800 backdrop-blur-xl p-3 animate-in fade-in slide-in-from-bottom-2 duration-150">
            <div className="flex items-center justify-between pb-2 border-b border-slate-800 mb-2">
              <span className="text-[11px] font-bold uppercase tracking-wider text-emerald-400 flex items-center gap-1">
                <Sparkles className="w-3 h-3" /> Sandbox Role Switcher
              </span>
              <span className="text-[10px] text-slate-400">Dev Mode</span>
            </div>

            <div className="space-y-1.5">
              <button
                onClick={() => switchRole('MERCHANT_OWNER')}
                className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors text-left ${
                  user?.role === 'MERCHANT_OWNER'
                    ? 'bg-emerald-600/20 text-emerald-300 border border-emerald-500/30'
                    : 'hover:bg-slate-800 text-slate-300'
                }`}
              >
                <Store className="w-4 h-4 text-emerald-400 shrink-0" />
                <div className="truncate">
                  <div className="font-semibold">Merchant Dashboard</div>
                  <div className="text-[10px] text-slate-400">Payments, QR, Billing, MT940</div>
                </div>
              </button>

              <button
                onClick={() => switchRole('SUPER_ADMIN')}
                className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors text-left ${
                  user?.role === 'SUPER_ADMIN'
                    ? 'bg-indigo-600/20 text-indigo-300 border border-indigo-500/30'
                    : 'hover:bg-slate-800 text-slate-300'
                }`}
              >
                <Shield className="w-4 h-4 text-indigo-400 shrink-0" />
                <div className="truncate">
                  <div className="font-semibold">Super Admin Console</div>
                  <div className="text-[10px] text-slate-400">KYC, Providers, Freezes</div>
                </div>
              </button>

              <button
                onClick={() => switchRole('PUBLIC')}
                className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors text-left ${
                  !isAuthenticated
                    ? 'bg-slate-800 text-white'
                    : 'hover:bg-slate-800 text-slate-300'
                }`}
              >
                <Globe className="w-4 h-4 text-blue-400 shrink-0" />
                <div className="truncate">
                  <div className="font-semibold">Public Landing & Checkout</div>
                  <div className="text-[10px] text-slate-400">Docs, Products, Hosted Links</div>
                </div>
              </button>
            </div>

            {isAuthenticated && (
              <div className="pt-2 mt-2 border-t border-slate-800">
                <button
                  onClick={() => switchRole('PUBLIC')}
                  className="w-full flex items-center justify-center gap-1.5 py-1.5 text-[11px] text-rose-400 hover:text-rose-300 transition-colors"
                >
                  <LogOut className="w-3 h-3" /> Clear Auth & Sign Out
                </button>
              </div>
            )}
          </div>
        )}

        {/* Toggle Pill Button */}
        <button
          onClick={() => setIsOpen(!isOpen)}
          className="flex items-center gap-2 px-3 py-1.5 rounded-full bg-slate-900/90 hover:bg-slate-800 text-slate-200 border border-slate-700/80 shadow-lg backdrop-blur-md transition-all text-xs font-medium group"
        >
          <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" />
          <span className="text-[11px] font-semibold text-slate-300 group-hover:text-white">
            Role: {isAuthenticated ? user?.role || 'Logged In' : 'Guest'}
          </span>
          {isOpen ? <ChevronDown className="w-3.5 h-3.5 text-slate-400" /> : <ChevronUp className="w-3.5 h-3.5 text-slate-400" />}
        </button>
      </div>
    </div>
  );
};
